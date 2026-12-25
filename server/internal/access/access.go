// Package access uzak cihazların eşleşmesini ve kimliğini yönetir (ADR-0010).
package access

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/store"
)

const (
	codeLifetime = 5 * time.Minute
	maxAttempts  = 5
	hostKey      = "remote_host"
)

var (
	ErrUnauthorized = errors.New("cihaz eşleşmemiş")
	ErrBadCode      = errors.New("kod geçersiz")
	ErrBadHost      = errors.New("adres geçersiz")

	hostPattern = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?\.[a-z0-9]([a-z0-9-]*[a-z0-9])?\.ts\.net$`)
)

type Access struct {
	store *store.Store
	now   func() time.Time

	mu       sync.Mutex
	host     string
	code     string // boşsa açık eşleşme yok
	user     string // kodun açtığı kişi
	expires  time.Time
	attempts int
	streams  map[string]map[*context.CancelFunc]struct{}
}

func New(s *store.Store) *Access {
	a := &Access{store: s, now: time.Now, streams: map[string]map[*context.CancelFunc]struct{}{}}
	host, err := s.Setting(context.Background(), hostKey)
	if err != nil {
		slog.Error("uzak adres okunamadı", "hata", err)
	}
	a.host = host
	return a
}

// NewCode kişinin cihazı için yeni kod üretir; önceki kod geçersiz olur.
func (a *Access) NewCode(userID string) (code string, expires time.Time) {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		panic(err) // işletim sisteminin rastgele kaynağı yok
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.code, a.user, a.expires, a.attempts = fmt.Sprintf("%06d", n), userID, a.now().Add(codeLifetime), 0
	return a.code, a.expires
}

func (a *Access) redeem(code string) (userID string, ok bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.code == "" || a.now().After(a.expires) {
		a.code = ""
		return "", false
	}
	if subtle.ConstantTimeCompare([]byte(code), []byte(a.code)) != 1 {
		if a.attempts++; a.attempts >= maxAttempts {
			a.code = ""
		}
		return "", false
	}
	a.code = ""
	return a.user, true
}

// Claim doğru kod karşılığında cihazın uzun ömürlü anahtarını verir.
func (a *Access) Claim(ctx context.Context, code, name string) (token string, err error) {
	userID, ok := a.redeem(code)
	if !ok {
		return "", ErrBadCode
	}
	name = strings.TrimSpace(name)
	if r := []rune(name); len(r) > 60 {
		name = string(r[:60])
	}
	if name == "" {
		name = "Adsız cihaz"
	}
	token = rand.Text() + rand.Text()
	return token, a.store.AddDevice(ctx, userID, name, Hash(token))
}

func (a *Access) Authenticate(ctx context.Context, token string) (store.Device, error) {
	if token == "" {
		return store.Device{}, ErrUnauthorized
	}
	d, err := a.store.DeviceByToken(ctx, Hash(token))
	if errors.Is(err, store.ErrNotFound) {
		err = ErrUnauthorized
	}
	return d, err
}

// Bind isteği cihaza bağlar: cihaz iptal edilince bağlam da kapanır.
func (a *Access) Bind(ctx context.Context, deviceID string) (context.Context, func()) {
	ctx, cancel := context.WithCancel(ctx)
	key := &cancel
	a.mu.Lock()
	if a.streams[deviceID] == nil {
		a.streams[deviceID] = map[*context.CancelFunc]struct{}{}
	}
	a.streams[deviceID][key] = struct{}{}
	a.mu.Unlock()
	return ctx, func() {
		cancel()
		a.mu.Lock()
		defer a.mu.Unlock()
		delete(a.streams[deviceID], key)
		if len(a.streams[deviceID]) == 0 {
			delete(a.streams, deviceID)
		}
	}
}

func (a *Access) Devices(ctx context.Context) ([]store.Device, error) {
	return a.store.ListDevices(ctx)
}

func (a *Access) Revoke(ctx context.Context, id string) error {
	if err := a.store.RevokeDevice(ctx, id); err != nil {
		return err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	for cancel := range a.streams[id] {
		(*cancel)()
	}
	return nil
}

// RevokeUser kişinin bütün cihazlarının bağlantısını keser.
func (a *Access) RevokeUser(ctx context.Context, userID string) error {
	a.mu.Lock()
	if a.user == userID {
		a.code = ""
	}
	a.mu.Unlock()
	list, err := a.Devices(ctx)
	for _, d := range list {
		if d.UserID == userID {
			err = errors.Join(err, a.Revoke(ctx, d.ID))
		}
	}
	return err
}

// RemoteHost izin verilen tek uzak addır; boşsa uzaktan erişim kapalıdır.
func (a *Access) RemoteHost() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.host
}

func (a *Access) SetRemoteHost(ctx context.Context, host string) error {
	if host != "" && !hostPattern.MatchString(host) {
		return ErrBadHost
	}
	if err := a.store.SetSetting(ctx, hostKey, host); err != nil {
		return err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.host = host
	if host == "" { // erişim kapanınca açık bağlantılar da kapanır
		a.code = ""
		for _, set := range a.streams {
			for cancel := range set {
				(*cancel)()
			}
		}
	}
	return nil
}

// Hash anahtarın saklanan özetidir.
func Hash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

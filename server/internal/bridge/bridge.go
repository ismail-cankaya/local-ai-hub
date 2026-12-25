package bridge

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"crypto/rand"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/secret"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/store"
)

const (
	settingsKey = "remote_control"
	defaultPort = 47800
)

// link kayıtlı eşleşmedir; bütünü şifreli saklanır.
type link struct {
	Port        int
	ClientID    string
	Fingerprint []byte
	Token       string
	Device      string
}

type State struct {
	Paired bool   `json:"paired"`
	Device string `json:"device,omitempty"`
	// Problem eşleşme varken neden kullanılamadığıdır: bridge_off ya da bridge_removed.
	Problem string `json:"problem,omitempty"`
}

type Bridge struct {
	store   *store.Store
	version string

	mu      sync.Mutex
	pending *client
	half    link
	expire  *time.Timer
}

func New(st *store.Store, version string) *Bridge { return &Bridge{store: st, version: version} }

func (b *Bridge) link(ctx context.Context) (l link, ok bool, err error) {
	raw, err := b.store.Setting(ctx, settingsKey)
	if err != nil || raw == "" {
		return l, false, err
	}
	// Başka bilgisayara geri yüklenen yedekte şifre açılmaz; eşleşme yokmuş gibi davranılır.
	plain, err := secret.Reveal(raw)
	if err != nil || json.Unmarshal([]byte(plain), &l) != nil {
		return link{}, false, nil
	}
	return l, true, nil
}

// open eşleşmiş bağlantı açar.
func (b *Bridge) open(ctx context.Context) (*client, error) {
	l, ok, err := b.link(ctx)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, errors.New("remote-control ile eşleşme yok")
	}
	c, err := dial(ctx, l.Port, l.Fingerprint)
	if err != nil {
		return nil, err
	}
	h, err := c.hello(ctx, l.ClientID, b.version, l.Token)
	if err == nil && !h.Paired {
		err = &agentError{Code: "unauthorized", Message: "eşleşme kaldırılmış"}
	}
	if err != nil {
		c.close()
		return nil, err
	}
	return c, nil
}

func (b *Bridge) State(ctx context.Context) (State, error) {
	l, ok, err := b.link(ctx)
	if err != nil || !ok {
		return State{}, err
	}
	s := State{Paired: true, Device: l.Device}
	c, err := b.open(ctx)
	switch {
	case err == nil:
		c.close()
	case isCode(err, "unauthorized"):
		s.Problem = "bridge_removed"
	default:
		s.Problem = "bridge_off"
	}
	return s, nil
}

// Pair kodu gönderir ve remote-control ekranındakiyle karşılaştırılacak sayıyı verir.
func (b *Bridge) Pair(ctx context.Context, code string, port int) (check string, err error) {
	if code = strings.TrimSpace(code); len(code) != 6 || strings.Trim(code, "0123456789") != "" || port < 0 || port > 65535 {
		return "", ErrCode
	}
	l := link{Port: cmp.Or(port, defaultPort), ClientID: newUUID()}
	b.drop(nil)
	c, err := dial(ctx, l.Port, nil)
	if err != nil {
		return "", err
	}
	h, err := c.hello(ctx, l.ClientID, b.version, "")
	if err == nil {
		check, err = c.begin(ctx, l.ClientID, code)
	}
	if err != nil {
		c.close()
		if isCode(err, "unauthorized") {
			return "", ErrCode
		}
		var e *agentError
		if errors.As(err, &e) {
			return "", fmt.Errorf("%w: %v", ErrRefused, err)
		}
		return "", err
	}
	l.Fingerprint, l.Device = c.fingerprint[:], h.DeviceName
	b.mu.Lock()
	b.pending, b.half = c, l
	b.expire = time.AfterFunc(2*time.Minute, func() { b.drop(c) })
	b.mu.Unlock()
	return check, nil
}

// drop bekleyen eşleşmeyi bırakır; only verilirse yalnızca o hâlâ bekliyorsa.
func (b *Bridge) drop(only *client) {
	b.mu.Lock()
	c := b.pending
	if c == nil || only != nil && c != only {
		b.mu.Unlock()
		return
	}
	b.pending = nil
	b.expire.Stop()
	b.mu.Unlock()
	c.close()
}

// Confirm kullanıcı sayıları karşılaştırdıktan sonra çağrılır; öteki ekrandaki onayı bekler.
func (b *Bridge) Confirm(ctx context.Context) error {
	b.mu.Lock()
	c, l := b.pending, b.half
	b.pending = nil
	if b.expire != nil {
		b.expire.Stop()
	}
	b.mu.Unlock()
	if c == nil {
		return ErrCode
	}
	defer c.close()
	var out struct{ Token, GuestUntil string }
	if err := c.call(ctx, decideLimit, "pairing.confirm", nil, &out); err != nil {
		return fmt.Errorf("%w: %v", ErrRefused, err)
	}
	if out.Token == "" || out.GuestUntil != "" {
		return fmt.Errorf("%w: misafir kodu kullanıldı", ErrRefused)
	}
	l.Token = out.Token
	raw, _ := json.Marshal(l)
	sealed, err := secret.Protect(string(raw))
	if err != nil {
		return err
	}
	return b.store.SetSetting(ctx, settingsKey, sealed)
}

// Forget eşleşmeyi bu tarafta siler; ajandaki kayıt remote-control'den kaldırılır.
func (b *Bridge) Forget(ctx context.Context) error {
	b.drop(nil)
	return b.store.SetSetting(ctx, settingsKey, "")
}

func newUUID() string {
	var u [16]byte
	_, _ = rand.Read(u[:]) // hata vermez
	u[6], u[8] = u[6]&0x0f|0x40, u[8]&0x3f|0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", u[:4], u[4:6], u[6:8], u[8:10], u[10:])
}

// Package connections MCP sunucularına bağlanır ve onaylanan araçlarını modele açar (ADR-0029).
package connections

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/helpers"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/secret"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/store"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/tools"
)

var (
	ErrInput   = errors.New("bağlantı bilgisi eksik ya da geçersiz")
	ErrConnect = errors.New("bağlanılamadı")
	errChanged = errors.New("aracın tanımı değişti ya da kapatıldı; kullanıcı Bağlantılar sayfasından yeniden açmalı")
)

const (
	connectLimit     = 2 * time.Minute // npx ilk açılışta paketi indirebilir
	idleLimit        = 5 * time.Minute
	maxTools         = 200
	shownDescription = 1000 // modele giden açıklama, karakter
)

// Input arayüzden gelen bağlantıdır. Secrets boş bırakılan anahtarın eski değerini korur.
type Input struct {
	ID, Name, Command, URL string
	Args                   []string
	Secrets                map[string]string
}

type Service struct {
	store *store.Store
	dir   string
	idle  time.Duration

	mu     sync.Mutex
	open   map[string]*session
	closed bool
}

func New(s *store.Store, dir string) *Service {
	return &Service{store: s, dir: dir, idle: idleLimit, open: map[string]*session{}}
}

// session tek bir sunucuyla açık bağlantıdır. ready kapanınca client ya da err doludur.
type session struct {
	ready  chan struct{}
	client *mcp.ClientSession
	err    error
	stop   func()
	timer  *time.Timer
	users  int
}

var header = regexp.MustCompile(`^[A-Za-z0-9_-]{1,80}$`)

func (in *Input) check() error {
	in.Name, in.Command, in.URL = strings.TrimSpace(in.Name), strings.TrimSpace(in.Command), strings.TrimSpace(in.URL)
	if in.Name == "" || len(in.Name) > 60 || (in.Command == "") == (in.URL == "") || len(in.Args) > 50 {
		return ErrInput
	}
	if in.URL != "" {
		u, err := url.Parse(in.URL)
		if err != nil || u.Host == "" || u.User != nil {
			return ErrInput
		}
		loopback := u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1" || u.Hostname() == "::1"
		if u.Scheme != "https" && (u.Scheme != "http" || !loopback) {
			return ErrInput
		}
	}
	for name, value := range in.Secrets {
		if !header.MatchString(name) || strings.ContainsAny(value, "\r\n\x00") {
			return ErrInput
		}
	}
	return nil
}

// slugOf araç adının başına gelecek kısa, ASCII adı üretir.
func slugOf(name string, taken []store.Connection) string {
	base := strings.Trim(regexp.MustCompile(`[^a-z0-9]+`).ReplaceAllString(store.Fold(name), "-"), "-")
	base = cmp.Or(base[:min(len(base), 20)], "mcp")
	slug := base
	for n := 2; slices.ContainsFunc(taken, func(c store.Connection) bool { return c.Slug == slug }); n++ {
		slug = fmt.Sprintf("%s-%d", base, n)
	}
	return slug
}

// Save bağlantıyı kaydeder ve araçlarını okumayı dener; okunamazsa hata bağlantının üstünde görünür.
func (s *Service) Save(ctx context.Context, userID string, in Input) (store.Connection, error) {
	if err := in.check(); err != nil {
		return store.Connection{}, err
	}
	all, err := s.store.Connections(ctx, userID)
	if err != nil {
		return store.Connection{}, err
	}
	c := store.Connection{ID: in.ID, Name: in.Name, Command: in.Command, Args: in.Args, URL: in.URL, Slug: slugOf(in.Name, all)}
	secrets := map[string]string{}
	if in.ID != "" {
		at := slices.IndexFunc(all, func(x store.Connection) bool { return x.ID == in.ID })
		if at < 0 {
			return c, store.ErrNotFound
		}
		c.Slug = all[at].Slug
		// Anahtar yalnızca aynı programa ya da adrese giderken korunur; adresi değişen bağlantı anahtarı yeniden ister.
		if same := all[at].Command == c.Command && all[at].URL == c.URL; same {
			old, err := reveal(all[at].Secrets)
			if err != nil {
				return c, err
			}
			for name := range in.Secrets {
				secrets[name] = old[name]
			}
		}
	}
	for name, value := range in.Secrets {
		if value != "" {
			secrets[name] = value
		}
	}
	raw, _ := json.Marshal(secrets)
	if c.Secrets, err = secret.Protect(string(raw)); err != nil {
		return c, err
	}
	if c, err = s.store.SaveConnection(ctx, userID, c); err != nil {
		return c, err
	}
	s.drop(c.ID)
	return s.Refresh(ctx, userID, c.ID)
}

func reveal(protected string) (out map[string]string, err error) {
	if protected == "" {
		return map[string]string{}, nil
	}
	raw, err := secret.Reveal(protected)
	if err != nil {
		return nil, err
	}
	return out, json.Unmarshal([]byte(raw), &out)
}

// Refresh sunucuya yeniden bağlanıp araçlarını okur. Bağlanamamak hata değil, bağlantının durumudur.
func (s *Service) Refresh(ctx context.Context, userID, id string) (store.Connection, error) {
	c, err := s.store.Connection(ctx, userID, id)
	if err != nil {
		return c, err
	}
	s.drop(id)
	_, release, err := s.use(ctx, c)
	if err == nil {
		release()
	} else if ctx.Err() == nil {
		slog.Warn("bağlantı kurulamadı", "bağlantı", c.Name, "hata", err)
		if err := s.store.ConnectionFailed(ctx, id, clip(err.Error(), 1000)); err != nil {
			return c, err
		}
	}
	return s.store.Connection(ctx, userID, id)
}

func (s *Service) SetEnabled(ctx context.Context, userID, id string, enabled bool) error {
	if err := s.store.EnableConnection(ctx, userID, id, enabled); err != nil {
		return err
	}
	if !enabled {
		s.drop(id)
	}
	return nil
}

func (s *Service) Delete(ctx context.Context, userID, id string) error {
	if err := s.store.DeleteConnection(ctx, userID, id); err != nil {
		return err
	}
	s.drop(id)
	return nil
}

// Tools açık bağlantıların onaylanmış araçlarıdır; sunucuya ilk çağrıda bağlanılır.
func (s *Service) Tools(ctx context.Context, userID string) (out []tools.Tool, err error) {
	all, err := s.store.Connections(ctx, userID)
	for _, c := range all {
		if !c.Enabled {
			continue
		}
		for _, t := range c.Tools {
			if t.Enabled {
				out = append(out, tools.Tool{Name: c.Slug + "__" + t.Name, Level: tools.Level(t.Level), Private: true,
					Description: clip(t.Description, shownDescription), Parameters: t.Parameters,
					Run: func(ctx context.Context, call tools.Call) (tools.Result, error) {
						return s.call(ctx, userID, c.ID, t.Name, t.Fingerprint, call.Args)
					}})
			}
		}
	}
	return out, err
}

func (s *Service) call(ctx context.Context, userID, id, tool, fingerprint string, args json.RawMessage) (out tools.Result, err error) {
	c, err := s.store.Connection(ctx, userID, id)
	if err != nil {
		return out, err
	}
	client, release, err := s.use(ctx, c)
	if err != nil {
		return out, fmt.Errorf("%w: %v", ErrConnect, err)
	}
	defer release()
	// Bağlanırken tanımlar yeniden okundu; kullanıcının onayladığı tanım hâlâ bu mu?
	if c, err = s.store.Connection(ctx, userID, id); err != nil {
		return out, err
	}
	if !c.Enabled || !slices.ContainsFunc(c.Tools, func(t store.ConnectionTool) bool {
		return t.Name == tool && t.Enabled && t.Fingerprint == fingerprint
	}) {
		return out, errChanged
	}
	res, err := client.CallTool(ctx, &mcp.CallToolParams{Name: tool, Arguments: args})
	if err != nil {
		s.drop(id) // bir sonraki çağrı temiz bağlantıyla başlar
		return out, err
	}
	if out.Text = textOf(res); res.IsError {
		return out, errors.New(cmp.Or(out.Text, "sunucu hata bildirdi"))
	}
	return out, nil
}

func textOf(res *mcp.CallToolResult) string {
	var b strings.Builder
	for _, c := range res.Content {
		switch c := c.(type) {
		case *mcp.TextContent:
			b.WriteString(c.Text + "\n")
		case *mcp.EmbeddedResource:
			if c.Resource != nil && c.Resource.Text != "" {
				b.WriteString(c.Resource.Text + "\n")
			}
		case *mcp.ResourceLink:
			b.WriteString(c.URI + "\n")
		default:
			b.WriteString("(metin olmayan içerik gösterilmedi)\n")
		}
	}
	if b.Len() == 0 && res.StructuredContent != nil {
		raw, _ := json.Marshal(res.StructuredContent)
		b.Write(raw)
	}
	return strings.TrimSpace(b.String())
}

// use açık bağlantıyı verir, yoksa kurar. Aynı anda gelen istekler tek bağlantıyı paylaşır.
func (s *Service) use(ctx context.Context, c store.Connection) (*mcp.ClientSession, func(), error) {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil, nil, ErrConnect
	}
	x, ok := s.open[c.ID]
	if !ok {
		x = &session{ready: make(chan struct{}), stop: func() {}}
		x.timer = time.AfterFunc(s.idle, func() { s.expire(c.ID, x) })
		s.open[c.ID] = x
		go s.connect(c, x)
	}
	x.users++
	s.mu.Unlock()
	release := func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		x.users--
		x.timer.Reset(s.idle)
	}
	select {
	case <-x.ready:
	case <-ctx.Done():
		release()
		return nil, nil, ctx.Err()
	}
	if x.err != nil {
		release()
		s.dropIf(c.ID, x)
		return nil, nil, x.err
	}
	return x.client, release, nil
}

func (s *Service) connect(c store.Connection, x *session) {
	ctx, cancel := context.WithTimeout(context.Background(), connectLimit)
	defer cancel()
	client, stop, err := s.dial(ctx, c)
	stop = sync.OnceFunc(stop)
	if err == nil {
		err = s.sync(ctx, c.ID, client)
	}
	s.mu.Lock()
	current := s.open[c.ID] == x
	x.client, x.err, x.stop = client, err, stop
	s.mu.Unlock()
	if err != nil || !current { // bağlanırken kapatıldı
		stop()
		if err == nil {
			x.err = ErrConnect
		}
	}
	close(x.ready)
}

func (s *Service) dial(ctx context.Context, c store.Connection) (*mcp.ClientSession, func(), error) {
	secrets, err := reveal(c.Secrets)
	if err != nil {
		return nil, func() {}, err
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "local-ai-hub", Version: "1"}, &mcp.ClientOptions{
		Capabilities: &mcp.ClientCapabilities{},
		ToolListChangedHandler: func(ctx context.Context, r *mcp.ToolListChangedRequest) {
			go func() { // tanımı değişen araç, sonraki çağrıdan önce kapanır
				ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Minute)
				defer cancel()
				if err := s.sync(ctx, c.ID, r.Session); err != nil {
					s.drop(c.ID)
				}
			}()
		},
	})
	if c.URL != "" {
		x, err := client.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: c.URL, DisableStandaloneSSE: true, MaxRetries: -1,
			HTTPClient: &http.Client{Transport: withHeaders{secrets}}}, nil)
		if err != nil {
			return nil, func() {}, err
		}
		return x, func() { _ = x.Close() }, nil
	}
	dir := filepath.Join(s.dir, c.Slug)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, func() {}, err
	}
	cmd := exec.Command(c.Command, c.Args...)
	cmd.Dir, cmd.Env = dir, environment(secrets)
	said := &tail{}
	cmd.Stderr = said
	group, err := helpers.Contain(cmd)
	if err != nil {
		return nil, func() {}, err
	}
	x, err := client.Connect(ctx, &started{mcp.CommandTransport{Command: cmd, TerminateDuration: time.Second}, group}, nil)
	stop := func() {
		if x != nil {
			_ = x.Close()
		}
		group.Close()
	}
	if err != nil {
		if text := said.String(); text != "" {
			err = fmt.Errorf("%w\n%s", err, text)
		}
		return nil, stop, err
	}
	return x, stop, nil
}

// started programı açılır açılmaz gruba alır; böylece alt programları da birlikte kapanır.
type started struct {
	mcp.CommandTransport
	group *helpers.Group
}

func (t *started) Connect(ctx context.Context) (mcp.Connection, error) {
	c, err := t.CommandTransport.Connect(ctx)
	if err == nil {
		err = t.group.Add(t.Command.Process.Pid)
	}
	return c, err
}

type withHeaders struct{ headers map[string]string }

func (t withHeaders) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	for name, value := range t.headers {
		r.Header.Set(name, value)
	}
	return http.DefaultTransport.RoundTrip(r)
}

var passed = []string{"PATH", "PATHEXT", "SYSTEMROOT", "SYSTEMDRIVE", "WINDIR", "COMSPEC", "TEMP", "TMP", "USERPROFILE", "HOMEDRIVE", "HOMEPATH", "APPDATA", "LOCALAPPDATA",
	"PROGRAMDATA", "PROGRAMFILES", "PROGRAMFILES(X86)", "NUMBER_OF_PROCESSORS", "PROCESSOR_ARCHITECTURE", "USERNAME", "LANG"}

// environment programa yalnızca çalışması için gerekenleri ve kullanıcının verdiklerini geçirir.
func environment(secrets map[string]string) (out []string) {
	for _, name := range passed {
		if v, ok := os.LookupEnv(name); ok {
			out = append(out, name+"="+v)
		}
	}
	for name, value := range secrets {
		out = append(out, name+"="+value)
	}
	return out
}

// tail programın hata çıktısının sonunu saklar.
type tail struct {
	mu   sync.Mutex
	kept []byte
}

func (t *tail) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.kept = append(t.kept, p...)
	if over := len(t.kept) - 800; over > 0 {
		t.kept = t.kept[over:]
	}
	return len(p), nil
}

func (t *tail) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return strings.TrimSpace(strings.ToValidUTF8(string(t.kept), ""))
}

var toolName = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,80}$`)

func (s *Service) sync(ctx context.Context, id string, client *mcp.ClientSession) error {
	list := []store.ConnectionTool{}
	for t, err := range client.Tools(ctx, nil) {
		if err != nil {
			return err
		}
		if len(list) == maxTools {
			break
		}
		parameters, err := json.Marshal(t.InputSchema)
		if err != nil || !toolName.MatchString(t.Name) {
			slog.Warn("araç atlandı", "ad", t.Name, "hata", err)
			continue
		}
		level := levelOf(t.Annotations)
		sum := sha256.Sum256([]byte(t.Name + "\x00" + t.Description + "\x00" + string(level) + "\x00" + string(parameters)))
		list = append(list, store.ConnectionTool{Name: t.Name, Level: string(level), Description: t.Description, Parameters: parameters, Fingerprint: hex.EncodeToString(sum[:])})
	}
	return s.store.SyncConnection(ctx, id, list)
}

// levelOf sunucunun ipucunu en iyimser haliyle bile "sormadan çalışır" saymaz.
func levelOf(a *mcp.ToolAnnotations) tools.Level {
	switch {
	case a != nil && a.ReadOnlyHint:
		return tools.Network
	case a != nil && a.DestructiveHint != nil && !*a.DestructiveHint:
		return tools.Write
	default:
		return tools.Danger
	}
}

func (s *Service) expire(id string, x *session) {
	s.mu.Lock()
	busy := x.users > 0
	if busy {
		x.timer.Reset(s.idle)
	}
	s.mu.Unlock()
	if !busy {
		s.dropIf(id, x)
	}
}

func (s *Service) drop(id string) {
	s.mu.Lock()
	x := s.open[id]
	s.mu.Unlock()
	if x != nil {
		s.dropIf(id, x)
	}
}

func (s *Service) dropIf(id string, x *session) {
	s.mu.Lock()
	mine := s.open[id] == x
	if mine {
		delete(s.open, id)
	}
	x.timer.Stop()
	stop := x.stop
	s.mu.Unlock()
	if mine {
		stop()
	}
}

func (s *Service) Shutdown() {
	s.mu.Lock()
	s.closed = true
	var ids []string
	for id := range s.open {
		ids = append(ids, id)
	}
	s.mu.Unlock()
	for _, id := range ids {
		s.drop(id)
	}
}

func clip(text string, n int) string {
	if r := []rune(text); len(r) > n {
		return string(r[:n]) + "…"
	}
	return text
}

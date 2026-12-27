package browser

import (
	"context"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/helpers"
)

//go:embed page.js
var pageScript string

//go:embed watch.js
var watchScript string

const (
	world      = "hub"
	partSize   = 3000            // tek seferde verilen metin, karakter
	humanTime  = 2 * time.Minute // gerçek tıklamadan sonra sayfanın veri gönderebildiği süre
	startLimit = 20 * time.Second
	loadLimit  = 15 * time.Second
	maxPage    = 30 << 20
)

var (
	errBusy    = errors.New("tarayıcı şu anda başka bir sohbette kullanılıyor")
	errNotOpen = errors.New("açık sayfa yok; önce browse_open ile bir adres aç")
	errAddress = errors.New("yalnızca http ve https adresleri açılır")
)

type Options struct {
	Dir      string // geçici profillerin klasörü
	Dial     Dial
	Headless bool          // penceresiz; yalnızca sınama için
	Idle     time.Duration // kullanılmayan pencerenin ömrü
}

// Browser aynı anda tek pencere açar; pencere onu açan sohbetindir.
type Browser struct {
	opts Options
	path string // kurulu tarayıcı; yoksa boş

	mu   sync.Mutex
	open *window
	chat string
	used time.Time
	idle *time.Timer

	printing sync.Mutex
}

func New(o Options) *Browser {
	if o.Idle == 0 {
		o.Idle = 15 * time.Minute
	}
	_ = os.RemoveAll(o.Dir) // önceki çalışmadan kalan profil
	return &Browser{opts: o, path: installed()}
}

func installed() string {
	for _, name := range []string{`Google\Chrome\Application\chrome.exe`, `Microsoft\Edge\Application\msedge.exe`} {
		for _, root := range []string{"ProgramFiles", "ProgramFiles(x86)", "LocalAppData"} {
			if path := filepath.Join(os.Getenv(root), name); os.Getenv(root) != "" {
				if _, err := os.Stat(path); err == nil {
					return path
				}
			}
		}
	}
	return ""
}

func (b *Browser) Close() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.drop()
}

func (b *Browser) drop() {
	if b.idle != nil {
		b.idle.Stop()
	}
	if b.open != nil {
		b.open.close()
		b.open = nil
	}
}

// with pencereyi bu sohbet için kullanır; create yoksa açar.
func (b *Browser) with(ctx context.Context, chat string, create bool, use func(*window) (Page, error)) (Page, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.open != nil && b.open.gone() {
		b.drop()
	}
	if b.open != nil && b.chat != chat {
		if !create {
			return Page{}, errNotOpen
		}
		if time.Since(b.used) < 20*time.Second || b.open.humanWithin(2*time.Minute) {
			return Page{}, errBusy
		}
		b.drop()
	}
	if b.open == nil {
		if !create {
			return Page{}, errNotOpen
		}
		w, err := start(ctx, b.path, b.opts)
		if err != nil {
			return Page{}, fmt.Errorf("tarayıcı açılamadı: %w", err)
		}
		b.open, b.chat = w, chat
	}
	page, err := use(b.open)
	b.used = time.Now()
	if b.idle != nil {
		b.idle.Stop()
	}
	b.idle = time.AfterFunc(b.opts.Idle, b.expire)
	return page, err
}

func (b *Browser) expire() {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.open == nil {
		return
	}
	if time.Since(b.used) < b.opts.Idle || b.open.humanWithin(b.opts.Idle) {
		b.idle = time.AfterFunc(b.opts.Idle, b.expire)
		return
	}
	b.drop()
}

// Page bir adımdan sonra sayfanın durumudur.
type Page struct {
	Title string `json:"title"`
	URL   string `json:"url"`
	Text  string `json:"text"`

	Stop    string   // boş değilse adım yapılmadı, kullanıcıya bırakıldı
	Blocked []string // sayfanın göndermek isteyip gönderemediği yerler
	Shot    []byte   // JPEG
}

type window struct {
	cdp     *cdp
	cmd     *exec.Cmd
	group   *helpers.Group
	proxy   *proxy
	profile string
	page    string // sayfanın oturumu
	frame   string

	mu      sync.Mutex
	human   time.Time // pencerede son gerçek tıklama ya da tuş
	loading bool
	changed time.Time
	blocked []string
	left    bool // sayfa bütünüyle gönderilmek istendi
}

func start(ctx context.Context, path string, o Options) (_ *window, err error) {
	if path == "" {
		return nil, errors.New("Chrome ya da Edge bulunamadı")
	}
	if err := os.MkdirAll(o.Dir, 0o700); err != nil {
		return nil, err
	}
	w := &window{}
	defer func() {
		if err != nil {
			w.close()
		}
	}()
	if w.profile, err = os.MkdirTemp(o.Dir, "profil-"); err != nil {
		return nil, err
	}
	if w.proxy, err = newProxy(o.Dial); err != nil {
		return nil, err
	}
	args := []string{
		"--user-data-dir=" + w.profile, "--remote-debugging-port=0",
		"--proxy-server=http://" + w.proxy.addr, "--proxy-bypass-list=<-loopback>", "--disable-quic", "--force-webrtc-ip-handling-policy=disable_non_proxied_udp",
		"--no-first-run", "--no-default-browser-check", "--disable-sync", "--disable-background-networking", "--disable-component-update", "--disable-extensions", "--disable-default-apps",
		"--deny-permission-prompts", "--disable-save-password-bubble", "--window-size=1200,900",
	}
	if o.Headless {
		args = append(args, "--headless=new")
	}
	w.cmd = exec.Command(path, append(args, "about:blank")...)
	if w.group, err = helpers.Contain(w.cmd); err != nil {
		return nil, err
	}
	w.cmd.SysProcAttr = &syscall.SysProcAttr{} // pencere görünsün
	if err = w.cmd.Start(); err != nil {
		return nil, err
	}
	if err = w.group.Add(w.cmd.Process.Pid); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, startLimit)
	defer cancel()
	address, err := w.address(ctx)
	if err != nil {
		return nil, err
	}
	if w.cdp, err = dial(ctx, address, w.event); err != nil {
		return nil, err
	}
	return w, w.prepare(ctx)
}

// address tarayıcının yazdığı denetim adresini bekler.
func (w *window) address(ctx context.Context) (string, error) {
	for {
		raw, err := os.ReadFile(filepath.Join(w.profile, "DevToolsActivePort"))
		if port, path, ok := strings.Cut(strings.TrimSpace(string(raw)), "\n"); err == nil && ok {
			return "ws://127.0.0.1:" + strings.TrimSpace(port) + strings.TrimSpace(path), nil
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(50 * time.Millisecond):
		}
	}
}

type object = map[string]any

func (w *window) prepare(ctx context.Context) error {
	var targets struct {
		TargetInfos []struct{ TargetID, Type string }
	}
	if err := w.cdp.call(ctx, "", "Target.getTargets", nil, &targets); err != nil {
		return err
	}
	id := ""
	for _, t := range targets.TargetInfos {
		if t.Type == "page" {
			id = t.TargetID
		}
	}
	var attached struct{ SessionID string }
	if err := w.cdp.call(ctx, "", "Target.attachToTarget", object{"targetId": id, "flatten": true}, &attached); err != nil {
		return err
	}
	w.page = attached.SessionID
	if err := w.cdp.call(ctx, "", "Browser.setDownloadBehavior", object{"behavior": "deny"}, nil); err != nil {
		return err
	}
	for _, c := range guards {
		if err := w.cdp.call(ctx, w.page, c.method, c.params, nil); err != nil {
			return err
		}
	}
	var tree struct {
		FrameTree struct{ Frame struct{ ID string } }
	}
	if err := w.cdp.call(ctx, w.page, "Page.getFrameTree", nil, &tree); err != nil {
		return err
	}
	w.frame = tree.FrameTree.Frame.ID
	return nil
}

// policy istek sayılmayan bağlantıları kapatır; sayfanın kendi kuralına eklenir, onu gevşetemez.
const policy = "connect-src http://*:* https://*:* data: blob:; webrtc 'block'"

// guards sayfaya ve içindeki her çerçeve ile işçiye kurulan engellerdir.
var guards = []struct {
	method string
	params object
}{
	{"Page.enable", nil},
	{"Runtime.enable", nil},
	{"Network.enable", nil},
	{"Network.setBypassServiceWorker", object{"bypass": true}},
	{"Fetch.enable", object{"patterns": []object{{"urlPattern": "*"}, {"urlPattern": "*", "requestStage": "Response"}}}},
	{"Runtime.addBinding", object{"name": "hubHuman", "executionContextName": world}},
	{"Page.addScriptToEvaluateOnNewDocument", object{"source": watchScript, "worldName": world}},
	{"Target.setAutoAttach", object{"autoAttach": true, "waitForDebuggerOnStart": true, "flatten": true}},
}

func (w *window) event(m message) {
	switch m.Method {
	case "Fetch.requestPaused":
		var p struct {
			RequestID    string
			ResourceType string
			Request      struct{ Method, URL string }

			ResponseStatusCode  int
			ResponseErrorReason string
			ResponseHeaders     []object
		}
		_ = json.Unmarshal(m.Params, &p)
		if p.ResponseStatusCode != 0 || p.ResponseErrorReason != "" {
			if kind, status := p.ResourceType, p.ResponseStatusCode; (status == 200 || status >= 400) && (kind == "Document" || kind == "Script" || kind == "Other") {
				go w.restrict(m.SessionID, p.RequestID, status, p.ResponseHeaders)
				return
			}
			w.cdp.tell(m.SessionID, "Fetch.continueResponse", object{"requestId": p.RequestID})
			return
		}
		switch p.Request.Method {
		case "GET", "HEAD", "OPTIONS":
			w.cdp.tell(m.SessionID, "Fetch.continueRequest", object{"requestId": p.RequestID})
		default:
			go w.judge(m.SessionID, p.RequestID, p.ResourceType, p.Request.URL)
		}
	case "Runtime.bindingCalled":
		w.mu.Lock()
		w.human = time.Now()
		w.mu.Unlock()
	case "Target.attachedToTarget":
		var p struct{ SessionID string }
		_ = json.Unmarshal(m.Params, &p)
		for _, c := range guards {
			w.cdp.tell(p.SessionID, c.method, c.params)
		}
		w.cdp.tell(p.SessionID, "Runtime.runIfWaitingForDebugger", nil)
	case "Page.javascriptDialogOpening":
		// Kullanıcı pencerede iş yapıyorsa kutuyu kendisi kapatır.
		if !w.humanWithin(humanTime) {
			w.cdp.tell(m.SessionID, "Page.handleJavaScriptDialog", object{"accept": false})
		}
	case "Page.frameStartedLoading", "Page.frameStoppedLoading":
		var p struct{ FrameID string }
		_ = json.Unmarshal(m.Params, &p)
		if p.FrameID == w.frame {
			w.mu.Lock()
			w.loading, w.changed = m.Method == "Page.frameStartedLoading", time.Now()
			w.mu.Unlock()
		}
	}
}

func (w *window) humanWithin(d time.Duration) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return time.Since(w.human) < d
}

// restrict sayfayı ek kuralla yeniden verir; tarayıcı kuralı yalnızca böyle uyguluyor.
func (w *window) restrict(session, request string, status int, headers []object) {
	ctx, cancel := context.WithTimeout(context.Background(), loadLimit)
	defer cancel()
	kept, size := []object{{"name": "Content-Security-Policy", "value": policy}}, 0
	for _, h := range headers {
		name, _ := h["name"].(string)
		value, _ := h["value"].(string)
		switch strings.ToLower(name) {
		case "content-length":
			size, _ = strconv.Atoi(value)
		case "content-encoding", "transfer-encoding": // gövde açılmış gelir
		default:
			kept = append(kept, h)
		}
	}
	var body struct {
		Body          string
		Base64Encoded bool
	}
	err := errors.New("sayfa çok büyük")
	if size <= maxPage {
		err = w.cdp.call(ctx, session, "Fetch.getResponseBody", object{"requestId": request}, &body)
	}
	if err != nil {
		w.cdp.tell(session, "Fetch.failRequest", object{"requestId": request, "errorReason": "Failed"})
		return
	}
	if !body.Base64Encoded {
		body.Body = base64.StdEncoding.EncodeToString([]byte(body.Body))
	}
	w.cdp.tell(session, "Fetch.fulfillRequest", object{"requestId": request, "responseCode": status, "responseHeaders": kept, "body": body.Body})
}

// judge veri gönderen isteği yalnızca pencerede gerçek bir insan varken bırakır.
func (w *window) judge(session, request, kind, address string) {
	if !w.humanWithin(humanTime) {
		time.Sleep(200 * time.Millisecond) // tıklama haberi istekten sonra gelebilir
	}
	if w.humanWithin(humanTime) {
		w.cdp.tell(session, "Fetch.continueRequest", object{"requestId": request})
		return
	}
	host := address
	if u, err := url.Parse(address); err == nil {
		host = u.Host
	}
	w.mu.Lock()
	w.blocked = append(w.blocked, host)
	w.left = w.left || kind == "Document"
	w.mu.Unlock()
	if kind == "Document" { // sayfa yerinde kalsın
		w.cdp.tell(session, "Fetch.fulfillRequest", object{"requestId": request, "responseCode": 204})
		return
	}
	w.cdp.tell(session, "Fetch.failRequest", object{"requestId": request, "errorReason": "BlockedByClient"})
}

func (w *window) gone() bool {
	select {
	case <-w.cdp.gone:
		return true
	default:
		return false
	}
}

func (w *window) close() {
	if w.cdp != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		_ = w.cdp.call(ctx, "", "Browser.close", nil, nil)
		cancel()
		_ = w.cdp.ws.CloseNow()
	}
	if w.group != nil {
		w.group.Close()
	}
	if w.cmd != nil && w.cmd.Process != nil {
		_ = w.cmd.Wait()
	}
	if w.proxy != nil {
		w.proxy.close()
	}
	if w.profile == "" {
		return
	}
	var err error
	for range 20 { // kapanan tarayıcı dosyalarını biraz geç bırakır
		if err = os.RemoveAll(w.profile); err == nil {
			return
		}
		time.Sleep(200 * time.Millisecond)
	}
	slog.Warn("tarayıcının geçici profili silinemedi", "klasör", w.profile, "hata", err)
}

// begin yeni bir model adımı başlatır: bundan sonra insan eli yeniden gerekir.
func (w *window) begin() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.human, w.blocked, w.left = time.Time{}, nil, false
}

func (w *window) settle(ctx context.Context) error {
	deadline := time.Now().Add(loadLimit)
	from := time.Now()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-w.cdp.gone:
			return errClosed
		case <-time.After(100 * time.Millisecond):
		}
		w.mu.Lock()
		quiet := !w.loading && time.Since(w.changed) > 500*time.Millisecond
		w.mu.Unlock()
		if quiet && time.Since(from) > 700*time.Millisecond || time.Now().After(deadline) {
			return nil
		}
	}
}

// eval betiği sayfanın göremediği ayrı bir dünyada çalıştırır.
func (w *window) eval(ctx context.Context, call string, out any) error {
	var in struct{ ExecutionContextID int }
	if err := w.cdp.call(ctx, w.page, "Page.createIsolatedWorld", object{"frameId": w.frame, "worldName": world}, &in); err != nil {
		return err
	}
	var res struct {
		Result           struct{ Value json.RawMessage }
		ExceptionDetails *struct{ Text string }
	}
	if err := w.cdp.call(ctx, w.page, "Runtime.evaluate", object{"expression": pageScript + "\n;" + call, "contextId": in.ExecutionContextID, "returnByValue": true}, &res); err != nil {
		return err
	}
	if res.ExceptionDetails != nil {
		return errors.New("sayfa okunamadı: " + res.ExceptionDetails.Text)
	}
	return json.Unmarshal(res.Result.Value, out)
}

// look sayfanın son hâlini verir.
func (w *window) look(ctx context.Context, stop string) (Page, error) {
	var p Page
	if err := w.eval(ctx, "hub.read()", &p); err != nil {
		return p, err
	}
	w.mu.Lock()
	p.Stop, p.Blocked = stop, w.blocked
	if w.left && stop == "" {
		p.Stop = "form gönderme"
	}
	w.mu.Unlock()
	var shot struct{ Data string }
	if err := w.cdp.call(ctx, w.page, "Page.captureScreenshot", object{"format": "jpeg", "quality": 60}, &shot); err != nil {
		slog.Warn("ekran görüntüsü alınamadı", "hata", err)
	}
	p.Shot, _ = base64.StdEncoding.DecodeString(shot.Data)
	return p, nil
}

func (w *window) visit(ctx context.Context, address string) (Page, error) {
	u, err := url.Parse(strings.TrimSpace(address))
	if err != nil || u.Scheme != "http" && u.Scheme != "https" || u.Host == "" || u.User != nil {
		return Page{}, errAddress
	}
	w.begin()
	var res struct{ ErrorText string }
	if err := w.cdp.call(ctx, w.page, "Page.navigate", object{"url": u.String()}, &res); err != nil {
		return Page{}, err
	}
	if res.ErrorText != "" {
		return Page{}, errors.New("sayfa açılamadı: " + res.ErrorText)
	}
	if err := w.settle(ctx); err != nil {
		return Page{}, err
	}
	return w.look(ctx, "")
}

// act tıklar ya da yazar; durulması gereken adımda sayfaya dokunmaz.
func (w *window) act(ctx context.Context, call string) (Page, error) {
	w.begin()
	var res struct {
		Missing bool
		Stop    string
		Wrong   string
	}
	if err := w.eval(ctx, call, &res); errors.Is(err, errClosed) || ctx.Err() != nil {
		return Page{}, err
	} else if err != nil {
		slog.Debug("adım sırasında sayfa değişti", "hata", err)
	}
	if res.Missing {
		return Page{}, errors.New("bu numarada bir öğe yok; sayfayı browse_read ile yeniden oku")
	}
	if res.Wrong != "" {
		return Page{}, errors.New(res.Wrong)
	}
	if res.Stop == "" {
		if err := w.settle(ctx); err != nil {
			return Page{}, err
		}
	}
	return w.look(ctx, res.Stop)
}

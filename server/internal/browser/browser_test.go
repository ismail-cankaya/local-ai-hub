package browser

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/store"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/tools"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/websearch"
)

const shop = `<!doctype html><title>Mağaza</title><h1>Kahveler</h1>
<table><tr><th>Ad</th><th>Fiyat</th></tr><tr><td>Yirgacheffe</td><td>420 TL</td></tr><tr><td>Santos</td><td>310 TL</td></tr></table>
<p style="display:none">GİZLİ YAZI</p><a href="/iki" target="_blank">İkinci sayfa</a>
<button onclick="document.getElementById('o').textContent='açıldı'">Ayrıntıyı göster</button><p id=o></p>
<button onclick="fetch('/post?js',{method:'POST',body:'x'})">Yenile</button>
<button onclick="navigator.sendBeacon('/post?beacon','x')">Ölç</button>
<button onclick="document.getElementById('f').submit()">İlerle</button>
<button onclick="const s=document.createElement('iframe');s.src='http://cerceve.deneme/ic';document.body.append(s)">Çerçeve</button>
<button onclick="new Worker('/isci.js')">İşçi</button>
<button onclick="try{const w=new WebSocket('ws://magaza.deneme/ws');w.onopen=()=>w.send('x')}catch{};const i=document.createElement('iframe');document.body.append(i);new i.contentWindow.WebSocket('ws://magaza.deneme/ws')">Soket</button>
<button onclick="confirm('Emin misin?');document.getElementById('o').textContent='soruldu'">Sor</button>
<button onclick="fetch('/post?sil',{method:'POST'})">HESABI SİL</button>
<form id=f method=post action="/post?form"><input name=q placeholder="Not"><select name=s><option>Az<option>Çok</select><button>Devam</button></form>
<form action="/ara"><input name=ara aria-label="Ara"><button>Bul</button></form>
<form method=post action="/post?giris"><input name=kullanici placeholder="E-posta"><input type=password name=p placeholder="Parola"><button type=button>Göster</button></form>
<form method=post action="/post?ode"><input autocomplete="cc-number" placeholder="Kart no"><input name=ad placeholder="Kart üzerindeki ad"></form>`

type site struct {
	*httptest.Server
	mu    sync.Mutex
	posts []string
	sock  int
}

func (s *site) sent() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.posts)
}

func newSite(t *testing.T) *site {
	s := &site{}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if r.Method == http.MethodPost {
			s.mu.Lock()
			s.posts = append(s.posts, r.URL.RawQuery)
			s.mu.Unlock()
			_, _ = io.WriteString(w, "alındı")
			return
		}
		switch r.URL.Path {
		case "/":
			w.Header().Set("Content-Encoding", "gzip")
			z := gzip.NewWriter(w)
			_, _ = io.WriteString(z, shop)
			_ = z.Close()
		case "/ic":
			_, _ = io.WriteString(w, `<script>fetch('/post?cerceve',{method:'POST'});new WebSocket('ws://magaza.deneme/ws')</script>`)
		case "/isci.js":
			w.Header().Set("Content-Type", "text/javascript")
			_, _ = io.WriteString(w, `fetch('/post?isci',{method:'POST'});new WebSocket('ws://magaza.deneme/ws')`)
		case "/ws":
			s.mu.Lock()
			s.sock++
			s.mu.Unlock()
		case "/uzun":
			_, _ = io.WriteString(w, "<title>Uzun</title>"+strings.Repeat("<p>satır satır</p>", 600)+"<p>SON</p>")
		case "/yerel":
			http.Redirect(w, r, "http://127.0.0.1:7410/", http.StatusFound)
		default:
			_, _ = io.WriteString(w, "<title>İkinci</title><nav>Menü<a href=/x></a></nav><main><p>İkinci sayfadasın</p>"+strings.Repeat("<p>uzun içerik</p>", 30)+"</main>")
		}
	}))
	t.Cleanup(s.Close)
	return s
}

type rig struct {
	t *testing.T
	b *Browser
	s *site
}

func newRig(t *testing.T) *rig {
	if installed() == "" {
		t.Skip("bu bilgisayarda Chrome ya da Edge yok")
	}
	s := newSite(t)
	b := New(Options{Dir: filepath.Join(t.TempDir(), "browser"), Headless: true, Dial: func(ctx context.Context, network, address string) (net.Conn, error) {
		if strings.HasSuffix(address, ".deneme:80") {
			return (&net.Dialer{}).DialContext(ctx, network, s.Listener.Addr().String())
		}
		return websearch.DialPublic(ctx, network, address)
	}})
	t.Cleanup(b.Close)
	return &rig{t, b, s}
}

func (r *rig) try(chat, name string, args any) (tools.Result, error) {
	raw, _ := json.Marshal(args)
	for _, x := range r.b.Tools() {
		if x.Name == name {
			return x.Run(r.t.Context(), tools.Call{UserID: store.LocalUserID, ChatID: chat, Args: raw})
		}
	}
	r.t.Fatal(name)
	return tools.Result{}, nil
}

func (r *rig) do(name string, args any) string {
	r.t.Helper()
	res, err := r.try("c1", name, args)
	if err != nil {
		r.t.Fatalf("%s %v: %v", name, args, err)
	}
	if len(res.Files) != 1 || len(res.Files[0].Data) < 500 {
		r.t.Fatalf("%s: ekran görüntüsü yok", name)
	}
	return res.Text
}

func (r *rig) ref(text, label string) string {
	r.t.Helper()
	m := regexp.MustCompile(`\[(e\d+) [^\]:]+: ` + regexp.QuoteMeta(label)).FindStringSubmatch(text)
	if m == nil {
		r.t.Fatalf("%q yok:\n%s", label, text)
	}
	return m[1]
}

func (r *rig) click(label string) string {
	r.t.Helper()
	return r.do("browse_click", object{"ref": r.ref(r.do("browse_read", object{}), label), "name": label})
}

func (r *rig) write(label, text string) string {
	r.t.Helper()
	return r.do("browse_type", object{"ref": r.ref(r.do("browse_read", object{}), label), "name": strings.TrimSuffix(label, " = "), "text": text})
}

func TestReadsClicksAndTypes(t *testing.T) {
	r := newRig(t)
	text := r.do("browse_open", object{"url": "http://magaza.deneme/"})
	for _, want := range []string{"Sayfa: Mağaza", "# Kahveler", "Yirgacheffe | 420 TL |", "bağlantı: İkinci sayfa"} {
		if !strings.Contains(text, want) {
			t.Fatalf("%q yok:\n%s", want, text)
		}
	}
	if strings.Contains(text, "GİZLİ YAZI") {
		t.Fatal("görünmeyen yazı modele gitti")
	}
	if text = r.click("Ayrıntıyı göster"); !strings.Contains(text, "açıldı") {
		t.Fatal(text)
	}
	read := r.do("browse_read", object{})
	if _, err := r.try("c1", "browse_click", object{"ref": r.ref(read, "Ayrıntıyı göster"), "name": "Zararsız"}); err == nil || !strings.Contains(err.Error(), "Ayrıntıyı göster") {
		t.Fatal("yanlış adla tıklandı", err)
	}
	if text = r.click("Sor"); !strings.Contains(text, "soruldu") {
		t.Fatal("onay kutusu sayfayı kilitledi", text)
	}
	if text = r.write("Not", "merhaba"); !strings.Contains(text, `= "merhaba"`) {
		t.Fatal(text)
	}
	if text = r.write("s = ", "çok"); !strings.Contains(text, `= "Çok"`) {
		t.Fatal(text)
	}
	if text = r.click("İkinci sayfa"); !strings.Contains(text, "İkinci sayfadasın") {
		t.Fatal(text)
	}
	if strings.Index(text, "İkinci sayfadasın") > strings.Index(text, "Menü") || strings.Count(text, "İkinci sayfadasın") != 1 || strings.Contains(text, "bağlantı: ]") {
		t.Fatal(text)
	}
	if _, err := r.try("c1", "browse_click", object{"ref": "e999"}); err == nil {
		t.Fatal("olmayan öğeye tıklandı")
	}
	text = r.do("browse_open", object{"url": "http://magaza.deneme/uzun"})
	if !strings.Contains(text, "Bölüm 1 / 3") || strings.Contains(text, "SON") || !strings.Contains(r.do("browse_read", object{"part": 3}), "SON") {
		t.Fatal(text[:200])
	}
}

func TestAlwaysStopsAtLoginPaymentAndSubmit(t *testing.T) {
	r := newRig(t)
	r.do("browse_open", object{"url": "http://magaza.deneme/"})
	for _, label := range []string{"Devam", "Bul", "HESABI SİL", "Göster"} {
		if text := r.click(label); !strings.HasPrefix(text, "DURDU") {
			t.Errorf("%s: durmadı\n%s", label, text[:200])
		}
	}
	for _, label := range []string{"E-posta", "Parola", "Kart no", "Kart üzerindeki ad"} {
		if text := r.write(label, "GİRDİ"); !strings.HasPrefix(text, "DURDU") || strings.Contains(text, "GİRDİ") {
			t.Errorf("%s: durmadı\n%s", label, text[:200])
		}
	}
	// Adı zararsız düğmeler: istek tarayıcıdan çıkarken durdurulur.
	if text := r.click("İlerle"); !strings.HasPrefix(text, "DURDU") || !strings.Contains(text, "Sayfa: Mağaza") {
		t.Error("betikle gönderilen formda durulmadı", text[:200])
	}
	for _, label := range []string{"Yenile", "Ölç", "Çerçeve", "İşçi", "Soket"} {
		r.click(label)
	}
	time.Sleep(time.Second)
	if sent := r.s.sent(); len(sent) != 0 || r.s.sock != 0 {
		t.Fatal("siteye veri gitti", sent, r.s.sock)
	}
	if text := r.click("Yenile"); !strings.Contains(text, "engellendi: magaza.deneme") {
		t.Fatal(text[:200])
	}
}

// Pencerede gerçek girdi varsa aynı form gider; modelin sonraki adımı izni kapatır.
func TestTheUserCanSubmitInTheWindow(t *testing.T) {
	r := newRig(t)
	r.do("browse_open", object{"url": "http://magaza.deneme/"})
	w := r.b.open
	var at struct{ X, Y float64 }
	if err := w.eval(t.Context(), `(() => { const b = [...document.querySelectorAll('button')].find((b) => b.textContent === 'Devam'); b.scrollIntoView(); const r = b.getBoundingClientRect(); return { x: r.x + r.width / 2, y: r.y + r.height / 2 } })()`, &at); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"mousePressed", "mouseReleased"} {
		if err := w.cdp.call(t.Context(), w.page, "Input.dispatchMouseEvent", object{"type": kind, "x": at.X, "y": at.Y, "button": "left", "clickCount": 1}, nil); err != nil {
			t.Fatal(err)
		}
	}
	for end := time.Now().Add(5 * time.Second); len(r.s.sent()) == 0; time.Sleep(50 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("kullanıcının gönderdiği form gitmedi")
		}
	}
	r.do("browse_open", object{"url": "http://magaza.deneme/"})
	r.click("Yenile")
	if sent := r.s.sent(); !slices.Equal(sent, []string{"form"}) {
		t.Fatal(sent)
	}
}

func TestPrivateAddressesStayClosed(t *testing.T) {
	r := newRig(t)
	for _, u := range []string{"file:///C:/Windows/win.ini", "chrome://version", "javascript:alert(1)", "http://a:b@magaza.deneme/", ""} {
		if _, err := r.try("c1", "browse_open", object{"url": u}); err == nil {
			t.Errorf("%q açıldı", u)
		}
	}
	for _, u := range []string{r.s.URL, "http://localhost:7410/", "http://magaza.deneme/yerel", "http://[::1]:7410/"} {
		res, err := r.try("c1", "browse_open", object{"url": u})
		if err == nil && !strings.Contains(res.Text, "Bu adrese bağlanılmadı.") {
			t.Errorf("%q açıldı: %s", u, res.Text)
		}
	}
}

func TestWindowBelongsToOneChatAndLeavesNothingBehind(t *testing.T) {
	r := newRig(t)
	if _, err := r.try("c1", "browse_read", object{}); err == nil {
		t.Fatal("açılmamış pencere okundu")
	}
	r.do("browse_open", object{"url": "http://magaza.deneme/"})
	if _, err := r.try("c2", "browse_read", object{}); err == nil {
		t.Fatal("başka sohbetin penceresi okundu")
	}
	if _, err := r.try("c2", "browse_open", object{"url": "http://magaza.deneme/"}); err == nil {
		t.Fatal("kullanılan pencere başka sohbete verildi")
	}
	r.b.mu.Lock()
	r.b.used = time.Now().Add(-time.Hour)
	r.b.mu.Unlock()
	if _, err := r.try("c2", "browse_open", object{"url": "http://magaza.deneme/"}); err != nil {
		t.Fatal(err)
	}
	r.b.Close()
	if left, _ := os.ReadDir(r.b.opts.Dir); len(left) != 0 {
		t.Fatal("profil kaldı", left)
	}
	for _, x := range r.b.Tools() {
		if x.Ready(t.Context(), tools.Call{UserID: "baskasi"}) || !x.OptIn {
			t.Fatal(x.Name)
		}
	}
}

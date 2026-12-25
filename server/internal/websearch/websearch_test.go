package websearch

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/store"
)

var ctx = context.Background()

func open(t *testing.T) *Searcher {
	t.Helper()
	s, err := store.Open(filepath.Join(t.TempDir(), "hub.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return New(s)
}

const page = `<html><head><title>Başlık &amp; konu</title><style>x</style></head><body><nav>menü</nav>
<article><h1>Haber</h1><p>Birinci <b>cümle</b>.</p><script>kötü()</script><p>İkinci <a href="x">bağ</a> ve
 son.</p></article><footer>alt</footer></body></html>`

func TestPageTextIsExtracted(t *testing.T) {
	title, text := htmlText(strings.NewReader(page))
	if title != "Başlık & konu" || text != "Haber\nBirinci cümle.\nİkinci bağ ve son." {
		t.Fatalf("%q %q", title, text)
	}
}

func TestLocalAddressesAreNeverOpened(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { hits.Add(1) }))
	defer srv.Close()
	x := open(t)
	port := srv.URL[strings.LastIndex(srv.URL, ":"):]
	for _, u := range []string{srv.URL, "http://localhost" + port, "http://[::1]" + port, "http://192.168.1.1/", "http://10.0.0.1/", "http://169.254.169.254/", "http://100.100.1.1/", "http://0.0.0.0" + port, "http://[64:ff9b::c0a8:101]/", "http://[2002:c0a8:101::]/", "file:///C:/Windows/win.ini", "http://[::ffff:127.0.0.1]" + port} {
		if _, err := x.read(ctx, u); err == nil {
			t.Errorf("%s açıldı", u)
		}
	}
	if hits.Load() != 0 {
		t.Fatalf("yerel adrese %d istek gitti", hits.Load())
	}
}

func TestTavilyRequest(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in map[string]any
		_ = json.NewDecoder(r.Body).Decode(&in)
		if r.URL.Path != "/search" || r.Header.Get("Authorization") != "Bearer tvly-1" || in["query"] != "hava durumu" {
			t.Errorf("%s %v %v", r.URL.Path, r.Header, in)
		}
		_, _ = w.Write([]byte(`{"results":[{"title":"A","url":"https://a.example/x","content":"özet"},{"title":"B","url":"javascript:alert(1)","content":""}]}`))
	}))
	defer srv.Close()
	got, err := tavily{base: srv.URL, key: "tvly-1"}.search(ctx, "hava durumu")
	if err != nil || len(got) != 1 || got[0].URL != "https://a.example/x" || got[0].Snippet != "özet" {
		t.Fatalf("%+v %v", got, err)
	}
}

func TestSearxngAndBadKey(t *testing.T) {
	code := 200
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(code)
		if r.URL.Query().Get("q") != "a b" || r.URL.Query().Get("format") != "json" {
			t.Errorf("%s", r.URL)
		}
		_, _ = w.Write([]byte(`{"results":[{"title":"A","url":"https://a.example","content":"x"}]}`))
	}))
	defer srv.Close()
	if got, err := (searxng{base: srv.URL}).search(ctx, "a b"); err != nil || len(got) != 1 {
		t.Fatalf("%+v %v", got, err)
	}
	code = 401
	if _, err := (searxng{base: srv.URL}).search(ctx, "a b"); !errors.Is(err, ErrKey) {
		t.Fatalf("%v", err)
	}
}

func TestSettingsHideTheKey(t *testing.T) {
	x := open(t)
	if x.Ready(ctx) {
		t.Fatal("ayarsız arama hazır")
	}
	if _, err := x.Lookup(ctx, "x"); !errors.Is(err, ErrOff) {
		t.Fatalf("%v", err)
	}
	if err := x.Configure(ctx, Settings{Provider: "tavily", Key: "tvly-gizli"}); err != nil || !x.Ready(ctx) {
		t.Fatal(err)
	}
	raw, _ := x.store.Setting(ctx, settingsKey)
	if strings.Contains(raw, "gizli") {
		t.Fatal("anahtar açık yazılmış")
	}
	got, _ := x.Settings(ctx)
	if got.Key != "" || !got.HasKey || got.Provider != "tavily" {
		t.Fatalf("%+v", got)
	}
	if err := x.Configure(ctx, Settings{Provider: "tavily"}); err != nil || !x.Ready(ctx) {
		t.Fatal("boş anahtar eskisini sildi")
	}
	if err := x.Configure(ctx, Settings{Provider: "searxng", URL: "ftp://x"}); !errors.Is(err, ErrAddress) {
		t.Fatalf("%v", err)
	}
	if err := x.Configure(ctx, Settings{}); err != nil || x.Ready(ctx) {
		t.Fatal("arama kapanmadı")
	}
}

func TestLookupOpensPagesAndSkipsBrokenOnes(t *testing.T) {
	x := open(t)
	x.provider = func(context.Context) (provider, error) {
		return fixed{{URL: "https://bozuk"}, {URL: "https://a", Title: "A"}, {URL: "https://b"}, {URL: "https://c"}, {URL: "https://d"}}, nil
	}
	x.open = func(_ context.Context, u string) (Page, error) {
		if u == "https://bozuk" {
			return Page{}, errors.New("404")
		}
		return Page{URL: u, Text: "metin"}, nil
	}
	got, err := x.Lookup(ctx, "q")
	if err != nil || len(got) != maxPages || got[0].URL != "https://a" || got[0].Title != "A" {
		t.Fatalf("%+v %v", got, err)
	}
}

type fixed []Result

func (f fixed) search(context.Context, string) ([]Result, error) { return f, nil }

func TestPublicAddresses(t *testing.T) {
	for addr, want := range map[string]bool{"8.8.8.8": true, "2a00:1450::1": true, "127.0.0.1": false, "::1": false, "10.1.1.1": false, "172.16.0.1": false,
		"100.64.0.1": false, "169.254.1.1": false, "fe80::1": false, "fd00::1": false, "64:ff9b::c0a8:101": false, "2002:c0a8:101::1": false, "::ffff:192.168.1.1": false, "224.0.0.1": false, "255.255.255.255": false} {
		if public(netip.MustParseAddr(addr)) != want {
			t.Errorf("%s: %v değil", addr, want)
		}
	}
}

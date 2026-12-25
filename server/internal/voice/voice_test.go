package voice

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/helpers"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/store"
)

// Test programı seslendirme programı yerine de geçer: aldığı argümanları ses dosyası diye yazar.
func TestMain(m *testing.M) {
	if os.Getenv("FAKE_TTS") == "" {
		os.Exit(m.Run())
	}
	for _, a := range os.Args {
		if name, ok := strings.CutPrefix(a, "--output-filename="); ok {
			_ = os.WriteFile(name, []byte("RIFF "+strings.Join(os.Args[1:], "|")), 0o600)
		}
	}
}

func TestSentences(t *testing.T) {
	for _, c := range []struct {
		name, text string
		want       []string
	}{
		{"iki cümle", "Merhaba! Nasılsın?", []string{"Merhaba!", "Nasılsın?"}},
		{"satır sonu cümleyi bölmez", "Uzun bir\ncümle bu. Öteki.", []string{"Uzun bir cümle bu.", "Öteki."}},
		{"biçim işaretleri okunmaz", "## Başlık\n\n- **Kalın** ve `kod`\n- [bağ](https://a.b) burada [1]", []string{"Başlık", "Kalın ve kod", "bağ burada"}},
		{"kod atlanır", "Şöyle:\n```go\nx := 1. Y\n```\nBitti.", []string{"Şöyle:", "Bitti."}},
		{"tablo", "| Ad | Yaş |\n|---|---|\n| Ali | 5 |", []string{"Ad, Yaş", "Ali, 5"}},
		{"kısaltma ve sıra sayısı bölünmez", "Dr. Ayşe 3. katta, vb. işler. Tamam.", []string{"Doktor Ayşe 3. katta, ve benzeri işler.", "Tamam."}},
		{"tarih, saat, oran", "25.12.2026 günü 14:30'da %20 indirim, 100 TL.", []string{"25 Aralık 2026 günü 14 30'da yüzde 20 indirim, 100 lira."}},
		{"ondalık", "Oran 3.5 ya da 1.250 oldu.", []string{"Oran 3.5 ya da 1250 oldu."}},
		{"adres", "Bak: https://example.com/a?b=1 işte.", []string{"Bak: bağlantı işte."}},
		{"boş", "```\nkod\n```", nil},
	} {
		if got := Sentences(c.text); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s:\n%q\nbeklenen\n%q", c.name, got, c.want)
		}
	}
	long := Sentences(strings.Repeat("uzun sözcükler, ", 60) + "son.")
	for _, s := range long {
		if len([]rune(s)) > maxSentence {
			t.Fatal("cümle bölünmedi:", len([]rune(s)))
		}
	}
}

// Cevap akarken okunan cümleler sonradan değişmemelidir.
func TestSentencesStayFixedWhileTextGrows(t *testing.T) {
	full := "# Plan\n\nİlk cümle bu. İkinci, Dr. Kaya'nın 3.5 puanı; %20'si.\n\n1. Birinci adım: `kod`\n2. **İkinci** adım.\n\n```py\nprint('a. B')\n```\n\n| A | B |\n|---|---|\n| 1 | 2 |\n\nSon cümle. Bitti!"
	want := Sentences(full)
	runes := []rune(full)
	for i := range runes {
		got := Sentences(string(runes[:i]))
		for j := 0; j < len(got)-1; j++ {
			if j >= len(want) || got[j] != want[j] {
				t.Fatalf("%d. harfte %d. cümle %q, sonunda %q", i, j, got[j], want)
			}
		}
	}
}

func TestSpeak(t *testing.T) {
	t.Setenv("FAKE_TTS", "1")
	ctx, dir := context.Background(), t.TempDir()
	st, err := store.Open(filepath.Join(dir, "hub.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	s := New(st, helpers.New(dir, Catalog))
	if _, err := s.Speak(ctx, "a"); !errors.Is(err, ErrNotInstalled) {
		t.Fatal(err)
	}
	put := func(path string) {
		path = filepath.Join(dir, path)
		_ = os.MkdirAll(filepath.Dir(path), 0o700)
		_ = os.WriteFile(path, nil, 0o600)
	}
	put("sherpa/x/bin/sherpa-onnx-offline-tts.exe")
	for _, f := range []string{"tr_TR-fettah-medium.onnx", "tokens.txt", "espeak-ng-data/phontab"} {
		put("voice-fettah/v/" + f)
	}
	s.command = func(ctx context.Context, _ string, args ...string) *exec.Cmd {
		return exec.CommandContext(ctx, os.Args[0], args...)
	}
	if err := s.Set(ctx, Settings{Voice: "voice-fettah", Speed: 1.25}); err != nil {
		t.Fatal(err)
	}
	wav, err := s.Speak(ctx, "-Işığı \"söndür\", ağaç")
	if err != nil {
		t.Fatal(err)
	}
	args := strings.Split(string(wav), "|")
	if !strings.Contains(string(wav), "--speed=1.25") {
		t.Fatal(args)
	}
	// Program argümanı eski kod sayfasıyla okur; çevrimden sonra eline doğru UTF-8 geçmelidir.
	if got := toANSI(t, args[len(args)-1]); got != "-Işığı \"söndür\", ağaç" {
		t.Fatalf("%q", got)
	}
	if args[len(args)-2] != "--" {
		t.Fatal("eksiyle başlayan cümle seçenek sayılırdı:", args)
	}
	for _, bad := range []Settings{{Voice: "voice-dfki", Speed: 1}, {Voice: "voice-fettah", Speed: 9}} {
		if s.Set(ctx, bad) == nil {
			t.Error("kabul edildi:", bad)
		}
	}
}

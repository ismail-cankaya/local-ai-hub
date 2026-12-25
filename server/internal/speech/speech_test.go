package speech

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/helpers"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/store"
)

// Test programı whisper-server yerine de geçer; model dosyasının içeriğini duyduğu metin sayar.
func TestMain(m *testing.M) {
	if os.Getenv("FAKE_WHISPER") == "" {
		os.Exit(m.Run())
	}
	f := flag.NewFlagSet("", flag.ExitOnError)
	model, port, path, host := f.String("m", "", ""), f.String("port", "", ""), f.String("request-path", "", ""), f.String("host", "", "")
	f.String("l", "", "")
	f.String("t", "", "")
	f.Bool("sns", false, "")
	_ = f.Parse(os.Args[1:])
	heard, _ := os.ReadFile(*model)
	http.HandleFunc(*path+"/inference", func(w http.ResponseWriter, r *http.Request) {
		file, _, err := r.FormFile("file")
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		if b, _ := io.ReadAll(file); string(b[:4]) != "RIFF" {
			http.Error(w, "wav değil", 400)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"text": string(heard)})
	})
	_ = http.ListenAndServe(*host+":"+*port, nil)
}

// wav verilen saniyede sessiz ses üretir.
func wav(seconds int) []byte {
	n := seconds * 32000
	b := []byte("RIFF\x00\x00\x00\x00WAVEfmt \x10\x00\x00\x00\x01\x00\x01\x00\x80\x3e\x00\x00\x00\x7d\x00\x00\x02\x00\x10\x00data")
	b = binary.LittleEndian.AppendUint32(b, uint32(n))
	binary.LittleEndian.PutUint32(b[4:], uint32(len(b)-8+n))
	return append(b, make([]byte, n)...)
}

func open(t *testing.T, models map[string]string) *Service {
	t.Setenv("FAKE_WHISPER", "1")
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "hub.db"))
	if err != nil {
		t.Fatal(err)
	}
	in := helpers.New(filepath.Join(dir, "helpers"), Catalog)
	s := New(st, in, filepath.Join(dir, "speech"))
	t.Cleanup(func() { s.Shutdown(); st.Close() })
	put := func(id, name, text string) {
		if err := os.MkdirAll(filepath.Join(dir, "helpers", id), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "helpers", id, name), []byte(text), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if models != nil {
		put("whisper", "whisper-server.exe", "")
		s.command = func(_ string, args ...string) *exec.Cmd { return exec.Command(os.Args[0], args...) }
	}
	for id, heard := range models {
		put(id, "model.bin", heard)
	}
	return s
}

func TestTranscribe(t *testing.T) {
	ctx := context.Background()
	if _, err := open(t, nil).Transcribe(ctx, wav(1)); !errors.Is(err, ErrNotInstalled) {
		t.Fatal("program yokken hata beklenirdi:", err)
	}
	s := open(t, map[string]string{"whisper-small": " Merhaba,\n dünya. \n", "whisper-turbo": "Başka."})
	if err := s.Select(ctx, "whisper-small"); err != nil {
		t.Fatal(err)
	}
	got, err := s.Transcribe(ctx, wav(1))
	if err != nil || got != "Merhaba, dünya." {
		t.Fatal(got, err)
	}
	if err := s.Select(ctx, "whisper-turbo"); err != nil {
		t.Fatal(err)
	}
	if got, err = s.Transcribe(ctx, wav(1)); got != "Başka." {
		t.Fatal("seçilen model kullanılmadı:", got, err)
	}
	if err := s.Select(ctx, "whisper"); !errors.Is(err, ErrNotInstalled) {
		t.Fatal("model olmayan seçildi:", err)
	}
	if _, err := s.Transcribe(ctx, []byte("ses değil")); !errors.Is(err, ErrAudio) {
		t.Fatal(err)
	}
}

func TestMeasureModelsOnOwnRecordings(t *testing.T) {
	ctx := context.Background()
	s := open(t, map[string]string{"whisper-small": Sentences[0], "whisper-turbo": strings.ToUpper(strings.Fields(Sentences[0])[0])})
	if _, err := s.Measure(ctx, "whisper-small"); !errors.Is(err, ErrNoRecordings) {
		t.Fatal(err)
	}
	if err := s.Record(0, wav(2)); err != nil {
		t.Fatal(err)
	}
	if err := s.Record(len(Sentences), wav(2)); !errors.Is(err, ErrAudio) {
		t.Fatal(err)
	}
	r, err := s.Measure(ctx, "whisper-small")
	if err != nil || r.ErrorRate != 0 || r.AudioSeconds != 2 || len(r.Heard) != 1 {
		t.Fatalf("%+v %v", r, err)
	}
	if r, _ = s.Measure(ctx, "whisper-turbo"); r.ErrorRate <= 0.5 || r.ErrorRate >= 1 {
		t.Fatalf("tek kelime duyan modelin hatası: %+v", r)
	}
	st, err := s.State(ctx)
	if err != nil || len(st.Results) != 2 || !st.Sentences[0].Recorded || st.Sentences[1].Recorded {
		t.Fatalf("%+v %v", st, err)
	}
}

func TestCleanDropsWhatWasNeverSaid(t *testing.T) {
	for in, want := range map[string]string{
		" [Müzik] ": "", "Altyazı M.K.": "", "İzlediğiniz için teşekkür ederim.": "", "...": "", "(gülüyor) Peki, olur.": "Peki, olur.",
		"Altyazılı film öner, abone olduğum yerlerden.": "Altyazılı film öner, abone olduğum yerlerden.", "Teşekkür ederim.": "Teşekkür ederim.",
	} {
		if got := clean(in); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
}

func TestErrorRate(t *testing.T) {
	for _, c := range []struct {
		said, heard string
		want        float64
	}{
		{"IŞIK açık, değil mi?", "ışık açık değil mi", 0},
		{"İzmir'e üç bilet al", "izmire üç bilet", 0.25},
		{"bir iki", "bir ve iki", 0.5},
	} {
		wrong, all := wordErrors(c.said, c.heard)
		if got := float64(wrong) / float64(all); got != c.want {
			t.Errorf("%q / %q: %v, beklenen %v", c.said, c.heard, got, c.want)
		}
	}
}

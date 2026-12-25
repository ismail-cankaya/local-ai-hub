package workspace

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/store"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/tools"
)

const (
	testLimit = 5 * time.Minute
	shown     = 200 // bir okumada en çok satır
	found     = 40  // aramada en çok satır
	maxSteps  = 30
)

const rules = "Bir projenin kopyasında çalışıyorsun; değişikliklerini kullanıcı sonra tek tek onaylayacak. " +
	"Önce ilgili dosyaları bul ve oku, sonra en küçük değişikliği code_edit ile yap. Dosyayı okumadan değiştirme. " +
	"code_test varsa değişiklikten sonra çalıştır ve hatayı düzelt. İş bitince neyi neden değiştirdiğini kısaca yaz."

func schema(properties string, required string) json.RawMessage {
	return json.RawMessage(`{"type":"object","properties":{` + properties + `},"required":[` + required + `]}`)
}

// Tools yalnızca çalışma alanı olan sohbette görünür ve orada başka araç bırakmaz.
func (s *Service) Tools() []tools.Tool {
	ready := func(ctx context.Context, c tools.Call) bool {
		_, err := s.store.ChatWorkspace(ctx, c.UserID, c.ChatID)
		return err == nil
	}
	list := []tools.Tool{
		{Name: "code_files", Rules: rules, Description: "Projedeki dosyaları listeler.",
			Parameters: schema(`"part":{"type":"string","description":"Yolda geçen metin; hepsi için boş bırak"}`, ""), Run: s.files},
		{Name: "code_read", Description: "Bir dosyayı okur.",
			Parameters: schema(`"path":{"type":"string"},"start":{"type":"integer","description":"İlk satır; verilmezse 1"}`, `"path"`), Run: s.read},
		{Name: "code_search", Description: "Dosyalarda bir metni arar; yolu ve satır numarasını verir.",
			Parameters: schema(`"text":{"type":"string"}`, `"text"`), Run: s.search},
		{Name: "code_edit", Description: "Dosyada bir bölümü değiştirir. old dosyada tam olarak bir kez geçmeli, girintisiyle aynen yazılmalı. Yeni dosya için old'u boş ver.",
			Parameters: schema(`"path":{"type":"string"},"old":{"type":"string"},"new":{"type":"string"}`, `"path","old","new"`), Run: s.edit},
		{Name: "code_test", Description: "Projenin testini çalıştırır ve çıktısını verir.", Parameters: schema("", ""), Timeout: testLimit + time.Minute, Run: s.runTest,
			Ready: func(ctx context.Context, c tools.Call) bool {
				w, err := s.store.ChatWorkspace(ctx, c.UserID, c.ChatID)
				return err == nil && w.Test != "" && s.env.Ready()
			}},
	}
	for i := range list {
		t := &list[i]
		t.Level, t.Private, t.Alone, t.Repeat, t.Steps = tools.Read, true, true, true, maxSteps
		if t.Ready == nil {
			t.Ready = ready
		}
	}
	return list
}

// in çağrının sohbetindeki kopyayı açar.
func (s *Service) in(ctx context.Context, c tools.Call, out any, do func(w store.Workspace) error) error {
	if err := tools.Decode(c.Args, out); err != nil {
		return err
	}
	w, err := s.store.ChatWorkspace(ctx, c.UserID, c.ChatID)
	if err != nil {
		return err
	}
	return do(w)
}

func (s *Service) files(ctx context.Context, c tools.Call) (out tools.Result, err error) {
	var in struct{ Part string }
	return out, s.in(ctx, c, &in, func(w store.Workspace) error {
		defer s.lock(w.ID)()
		root, err := s.open(w.ID, "work")
		if err != nil {
			return err
		}
		defer root.Close()
		names, _, err := list(root)
		var b strings.Builder
		n := 0
		for _, name := range names {
			if strings.Contains(strings.ToLower(name), strings.ToLower(in.Part)) {
				if n++; n <= shown {
					b.WriteString(name + "\n")
				}
			}
		}
		if n > shown {
			fmt.Fprintf(&b, "ve %d dosya daha; part ile daralt\n", n-shown)
		}
		out.Text = b.String()
		return err
	})
}

func (s *Service) read(ctx context.Context, c tools.Call) (out tools.Result, err error) {
	var in struct {
		Path  string
		Start int
	}
	return out, s.in(ctx, c, &in, func(w store.Workspace) error {
		data, err := s.load(w.ID, in.Path)
		if err != nil {
			return err
		}
		all := lines(string(data))
		from := min(max(in.Start, 1), max(len(all), 1))
		to := min(from+shown-1, len(all))
		out.Text = fmt.Sprintf("%s, satır %d-%d / %d\n%s", in.Path, from, to, len(all), strings.Join(all[from-1:to], "\n"))
		return nil
	})
}

// load metin dosyasını kopyadan okur.
func (s *Service) load(id, name string) ([]byte, error) {
	name, err := clean(name)
	if err != nil {
		return nil, err
	}
	defer s.lock(id)()
	root, err := s.open(id, "work")
	if err != nil {
		return nil, err
	}
	defer root.Close()
	data, err := root.ReadFile(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, errors.New("böyle bir dosya yok; code_files ile yollara bak")
	}
	if err == nil && !text(data) {
		err = errors.New("bu bir metin dosyası değil")
	}
	return data, err
}

func (s *Service) search(ctx context.Context, c tools.Call) (out tools.Result, err error) {
	var in struct{ Text string }
	return out, s.in(ctx, c, &in, func(w store.Workspace) error {
		if strings.TrimSpace(in.Text) == "" {
			return errors.New("aranacak metin boş")
		}
		defer s.lock(w.ID)()
		root, err := s.open(w.ID, "work")
		if err != nil {
			return err
		}
		defer root.Close()
		names, _, err := list(root)
		if err != nil {
			return err
		}
		var b strings.Builder
		n := 0
		for _, name := range names {
			data, err := root.ReadFile(name)
			if err != nil || !text(data) {
				continue
			}
			for i, l := range lines(string(data)) {
				if strings.Contains(strings.ToLower(l), strings.ToLower(in.Text)) {
					if n++; n <= found {
						fmt.Fprintf(&b, "%s:%d: %s\n", name, i+1, short(strings.TrimSpace(l), 160))
					}
				}
			}
		}
		if n > found {
			fmt.Fprintf(&b, "ve %d satır daha\n", n-found)
		}
		if out.Text = b.String(); n == 0 {
			out.Text = "Bulunamadı."
		}
		return nil
	})
}

func (s *Service) edit(ctx context.Context, c tools.Call) (out tools.Result, err error) {
	var in struct{ Path, Old, New string }
	return out, s.in(ctx, c, &in, func(w store.Workspace) error {
		name, err := clean(in.Path)
		if err != nil {
			return err
		}
		defer s.lock(w.ID)()
		root, err := s.open(w.ID, "work")
		if err != nil {
			return err
		}
		defer root.Close()
		data, err := read(root, name)
		if err != nil {
			return err
		}
		next, err := replace(data, in.Old, in.New)
		if err != nil {
			return err
		}
		if len(next) > maxFile {
			return ErrTooBig
		}
		if err := put(root, name, next); err != nil {
			return err
		}
		out.Text = "Değiştirildi: " + name
		if data == nil {
			out.Text = "Oluşturuldu: " + name
		}
		return nil
	})
}

// replace dosyanın satır sonu biçimini korur. data nil ise dosya yoktur.
func replace(data []byte, from, to string) ([]byte, error) {
	if !utf8.ValidString(to) {
		return nil, errors.New("yeni metin okunamadı")
	}
	if data == nil {
		if from != "" {
			return nil, errors.New("böyle bir dosya yok; yeni dosya için old'u boş ver")
		}
		return []byte(to), nil
	}
	if !text(data) {
		return nil, errors.New("bu bir metin dosyası değil")
	}
	if from == "" && len(data) > 0 {
		return nil, errors.New("dosya zaten var; değiştirmek için old'a var olan metni yaz")
	}
	old := string(data)
	windows := strings.Contains(old, "\r\n")
	plain := func(t string) string { return strings.ReplaceAll(t, "\r\n", "\n") }
	old, from, to = plain(old), plain(from), plain(to)
	if from != "" {
		switch strings.Count(old, from) {
		case 0:
			return nil, errors.New("old dosyada geçmiyor; code_read ile oku ve aynen yaz")
		case 1:
		default:
			return nil, errors.New("old dosyada birden çok geçiyor; çevresindeki satırları da ekle")
		}
	}
	next := strings.Replace(old, from, to, 1)
	if windows {
		next = strings.ReplaceAll(next, "\n", "\r\n")
	}
	return []byte(next), nil
}

func (s *Service) runTest(ctx context.Context, c tools.Call) (out tools.Result, err error) {
	return out, s.in(ctx, c, &struct{}{}, func(w store.Workspace) error {
		res, err := s.test(ctx, w)
		if err != nil {
			return err
		}
		verdict := "Test geçti."
		if res.Code != 0 {
			verdict = fmt.Sprintf("Test başarısız, çıkış kodu %d.", res.Code)
		}
		out.Text = verdict + "\n" + tail(res.Output, 3000)
		return nil
	})
}

func short(text string, n int) string {
	if r := []rune(text); len(r) > n {
		return string(r[:n]) + "…"
	}
	return text
}

// tail çıktının sonunu verir; hata orada yazar.
func tail(text string, n int) string {
	if r := []rune(text); len(r) > n {
		return "…" + string(r[len(r)-n:])
	}
	return text
}

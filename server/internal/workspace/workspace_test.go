package workspace

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/knowledge"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/store"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/tools"
)

var ctx = context.Background()

type fakeEnv struct {
	ready bool
	run   func(command string, files *os.Root, network bool, back func(string, []byte) error) (Outcome, error)
}

func (f *fakeEnv) Ready() bool { return f.ready }
func (f *fakeEnv) Run(_ context.Context, _, command string, files *os.Root, network bool, back func(string, []byte) error) (Outcome, error) {
	return f.run(command, files, network, back)
}

type lab struct {
	*testing.T
	*Service
	st     *store.Store
	env    *fakeEnv
	folder string
	w      store.Workspace
}

func start(t *testing.T) *lab {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "hub.db"))
	if err != nil {
		t.Fatal(err)
	}
	l := &lab{T: t, st: st, env: &fakeEnv{}, folder: filepath.Join(t.TempDir(), "proje")}
	l.Service = New(st, filepath.Join(t.TempDir(), "alanlar"), l.env)
	t.Cleanup(func() { l.Shutdown(); st.Close() })
	for name, body := range map[string]string{
		"src/a.go": "bir\r\niki\r\nüç\r\n", "src/b.go": "sabit\n", ".env": "SIR=1", ".env.example": "SIR=", ".git/config": "x",
		"node_modules/x/i.js": "x", "server.key": "x", "logo.png": "\x00\x01",
	} {
		l.write(name, body)
	}
	if l.w, err = l.Create(ctx, store.Workspace{UserID: store.LocalUserID, Folder: l.folder, Test: "test"}, "m"); err != nil {
		t.Fatal(err)
	}
	return l
}

func (l *lab) write(name, body string) {
	l.Helper()
	p := filepath.Join(l.folder, filepath.FromSlash(name))
	if err := errors.Join(os.MkdirAll(filepath.Dir(p), 0o700), os.WriteFile(p, []byte(body), 0o600)); err != nil {
		l.Fatal(err)
	}
}

func (l *lab) real(name string) string {
	data, err := os.ReadFile(filepath.Join(l.folder, filepath.FromSlash(name)))
	if err != nil {
		return "(yok)"
	}
	return string(data)
}

func (l *lab) call(name string, args map[string]any) (string, error) {
	l.Helper()
	raw, _ := json.Marshal(args)
	c := tools.Call{UserID: store.LocalUserID, ChatID: l.w.ChatID, Args: raw}
	for _, t := range l.Tools() {
		if t.Name == name && t.Ready(ctx, c) {
			out, err := t.Run(ctx, c)
			return out.Text, err
		}
	}
	return "", errors.New("araç hazır değil")
}

func (l *lab) edit(path, from, to string) {
	l.Helper()
	if _, err := l.call("code_edit", map[string]any{"path": path, "old": from, "new": to}); err != nil {
		l.Fatal(err)
	}
}

func (l *lab) state() State {
	l.Helper()
	s, err := l.State(ctx, store.LocalUserID, l.w.ID)
	if err != nil {
		l.Fatal(err)
	}
	return s
}

func TestNothingReachesTheFolderBeforeApproval(t *testing.T) {
	l := start(t)
	if out, err := l.call("code_files", nil); err != nil || out != ".env.example\nlogo.png\nsrc/a.go\nsrc/b.go\n" {
		t.Fatalf("%q %v", out, err)
	}
	if l.w.Skipped != 4 {
		t.Fatal(l.w.Skipped)
	}
	l.edit("src/a.go", "iki\n", "2\niki buçuk\n")
	l.edit("yeni.txt", "", "merhaba\n")
	before := l.real("src/a.go")
	if before != "bir\r\niki\r\nüç\r\n" || l.real("yeni.txt") != "(yok)" {
		t.Fatal("onaydan önce klasör değişti")
	}
	s := l.state()
	if len(s.Changes) != 2 || s.Changes[0].Path != "src/a.go" || s.Changes[0].Added != 2 || s.Changes[0].Removed != 1 || s.Changes[1].Kind != "added" {
		t.Fatalf("%+v", s.Changes)
	}
	// Yalnızca onaylanan dosya yazılır, satır sonları korunur.
	if err := l.Apply(ctx, store.LocalUserID, l.w.ID, []Pick{{s.Changes[0].Path, s.Changes[0].Hash}}); err != nil {
		t.Fatal(err)
	}
	if l.real("src/a.go") != "bir\r\n2\r\niki buçuk\r\nüç\r\n" || l.real("yeni.txt") != "(yok)" {
		t.Fatalf("%q", l.real("src/a.go"))
	}
	saved, _ := filepath.Glob(filepath.Join(l.dir, l.w.ID, "undo", "*", "src", "a.go"))
	if len(saved) != 1 {
		t.Fatal("eski hâli saklanmadı")
	}
	if err := l.Discard(ctx, store.LocalUserID, l.w.ID, nil); err != nil {
		t.Fatal(err)
	}
	if s = l.state(); len(s.Changes) != 0 {
		t.Fatalf("%+v", s.Changes)
	}
}

func TestApplyStopsWhenSomethingMoved(t *testing.T) {
	l := start(t)
	l.edit("src/a.go", "bir", "1")
	l.edit("src/b.go", "sabit", "değişken")
	all := l.state().Changes
	picks := []Pick{{all[0].Path, all[0].Hash}, {all[1].Path, all[1].Hash}}

	l.write("src/b.go", "kullanıcı yazdı\n")
	if err := l.Apply(ctx, store.LocalUserID, l.w.ID, picks); !errors.Is(err, ErrConflict) {
		t.Fatal(err)
	}
	if !strings.HasPrefix(l.real("src/a.go"), "bir") || l.real("src/b.go") != "kullanıcı yazdı\n" {
		t.Fatal("çatışmada dosya yazıldı")
	}
	// Kullanıcının görmediği içerik onaylanmış sayılmaz.
	l.edit("src/a.go", "1", "bambaşka")
	if err := l.Apply(ctx, store.LocalUserID, l.w.ID, picks[:1]); !errors.Is(err, ErrConflict) {
		t.Fatal(err)
	}
	// Kopyalanmayan bir dosyanın üstüne yazılamaz.
	if _, err := l.call("code_edit", map[string]any{"path": ".env", "old": "", "new": "SIR=2"}); !errors.Is(err, ErrPath) {
		t.Fatal(err)
	}
}

func TestRefreshTakesNewsAndKeepsModelsWork(t *testing.T) {
	l := start(t)
	l.edit("src/a.go", "iki", "2")
	l.edit("yeni.txt", "", "modelin")
	l.write("src/a.go", "kullanıcı\n") // iki taraf da değiştirdi
	l.write("src/b.go", "sabit\nek\n") // yalnızca kullanıcı
	l.write("docs/c.md", "c\n")        // kullanıcı ekledi
	l.write(".env", "SIR=2")           // hiç kopyalanmaz
	if err := os.Remove(filepath.Join(l.folder, "logo.png")); err != nil {
		t.Fatal(err)
	}
	if s := l.state(); s.Behind != 3 || strings.Join(s.Clashes, " ") != "src/a.go" {
		t.Fatalf("%+v", s.News)
	}
	out, err := l.Refresh(ctx, store.LocalUserID, l.w.ID)
	if err != nil || out.Behind != 3 || len(out.Clashes) != 1 {
		t.Fatalf("%+v %v", out, err)
	}
	if files, _ := l.call("code_files", nil); files != ".env.example\ndocs/c.md\nsrc/a.go\nsrc/b.go\nyeni.txt\n" {
		t.Fatalf("%q", files)
	}
	s := l.state()
	if s.Behind != 0 || len(s.Changes) != 2 || s.Changes[0].Path != "src/a.go" || s.Changes[1].Path != "yeni.txt" {
		t.Fatalf("%+v", s)
	}
	if l.real("src/a.go") != "kullanıcı\n" || l.real("yeni.txt") != "(yok)" {
		t.Fatal("yenileme asıl klasöre yazdı")
	}
	// Yenilenen dosyada model değişiklik yapıp yazabilir.
	l.edit("src/b.go", "ek", "ek satır")
	s = l.state()
	if err := l.Apply(ctx, store.LocalUserID, l.w.ID, []Pick{{s.Changes[1].Path, s.Changes[1].Hash}}); err != nil || l.real("src/b.go") != "sabit\nek satır\n" {
		t.Fatalf("%v %q", err, l.real("src/b.go"))
	}
	// Çakışan öneriden vazgeçilince klasördeki hâli alınır.
	if err := l.Discard(ctx, store.LocalUserID, l.w.ID, []string{"src/a.go"}); err != nil {
		t.Fatal(err)
	}
	if out, err = l.Refresh(ctx, store.LocalUserID, l.w.ID); err != nil || out.Behind != 1 || len(out.Clashes) != 0 {
		t.Fatalf("%+v %v", out, err)
	}
	if text, _ := l.call("code_read", map[string]any{"path": "src/a.go"}); !strings.Contains(text, "kullanıcı") {
		t.Fatal(text)
	}
	if _, err := l.Refresh(ctx, "baskasi", l.w.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatal(err)
	}
}

func TestRefreshWhenBothSidesAgreeOrFolderIsGone(t *testing.T) {
	l := start(t)
	l.edit("src/b.go", "sabit", "aynı")
	l.write("src/b.go", "aynı\n")
	if out, err := l.Refresh(ctx, store.LocalUserID, l.w.ID); err != nil || out.Behind != 1 {
		t.Fatalf("%+v %v", out, err)
	}
	if s := l.state(); len(s.Changes) != 0 || s.Behind != 0 {
		t.Fatalf("%+v", s)
	}
	if err := os.RemoveAll(l.folder); err != nil {
		t.Fatal(err)
	}
	if s := l.state(); s.Behind != 0 {
		t.Fatal("klasör yokken bütün dosyalar silinmiş sayıldı")
	}
	if _, err := l.Refresh(ctx, store.LocalUserID, l.w.ID); !errors.Is(err, knowledge.ErrFolderMissing) {
		t.Fatal(err)
	}
}

func TestPathsStayInside(t *testing.T) {
	l := start(t)
	for _, p := range []string{"../x", `..\x`, "/etc/passwd", `C:\Windows\win.ini`, "src/../../x", ".git/hooks/pre-commit", "GIT~1/config", ".git./config", "a:gizli", "con", "", ".ENV"} {
		if _, err := l.call("code_edit", map[string]any{"path": p, "old": "", "new": "x"}); err == nil {
			t.Errorf("%q kabul edildi", p)
		}
		if _, err := l.call("code_read", map[string]any{"path": p}); err == nil {
			t.Errorf("%q okundu", p)
		}
		if err := l.Apply(ctx, store.LocalUserID, l.w.ID, []Pick{{p, digest(nil)}}); err == nil {
			t.Errorf("%q uygulandı", p)
		}
	}
	if len(l.state().Changes) != 0 {
		t.Fatal("kopyada iz kaldı")
	}
}

func TestEditNeedsExactlyOneMatch(t *testing.T) {
	for _, c := range []struct{ data, from string }{{"a a", "a"}, {"a", "b"}, {"a", ""}, {"\x00", "a"}} {
		if _, err := replace([]byte(c.data), c.from, "x"); err == nil {
			t.Errorf("%+v kabul edildi", c)
		}
	}
	if _, err := replace(nil, "a", "x"); err == nil {
		t.Error("olmayan dosya değişti")
	}
}

func TestTestCommandRunsClosedAndBringsFilesBack(t *testing.T) {
	l := start(t)
	if _, err := l.call("code_test", nil); err == nil {
		t.Fatal("ortam yokken test aracı göründü")
	}
	l.env.ready = true
	l.edit("src/a.go", "bir", "1")
	l.env.run = func(command string, files *os.Root, network bool, back func(string, []byte) error) (Outcome, error) {
		data, _ := files.ReadFile("src/a.go")
		if command != "test" || network || !strings.HasPrefix(string(data), "1") {
			t.Errorf("%q %v %q", command, network, data)
		}
		for name, body := range map[string][]byte{"snapshot.txt": []byte("yeni"), "../kaçak": []byte("x"), ".env": []byte("x"), "src/b.go": nil} {
			if err := back(name, body); err != nil {
				return Outcome{}, err
			}
		}
		return Outcome{Output: strings.Repeat("x", 9000) + "SON", Code: 1}, nil
	}
	out, err := l.call("code_test", nil)
	if err != nil || !strings.Contains(out, "çıkış kodu 1") || !strings.HasSuffix(out, "SON") || len(out) > 4000 {
		t.Fatal(out, err)
	}
	var kinds []string
	for _, c := range l.state().Changes {
		kinds = append(kinds, c.Path+":"+c.Kind)
	}
	if strings.Join(kinds, " ") != "snapshot.txt:added src/a.go:changed src/b.go:deleted" {
		t.Fatal(kinds)
	}
	if l.real("src/b.go") != "sabit\n" {
		t.Fatal("test asıl klasöre dokundu")
	}
}

func TestSetupSeesOnlyTheOriginal(t *testing.T) {
	l := start(t)
	l.edit("src/a.go", "bir", "kötü")
	if err := l.SetCommands(ctx, store.LocalUserID, l.w.ID, "kur", "test"); err != nil {
		t.Fatal(err)
	}
	if err := l.Prepare(ctx, store.LocalUserID, l.w.ID); !errors.Is(err, ErrNoEnv) {
		t.Fatal(err)
	}
	l.env.ready = true
	l.env.run = func(command string, files *os.Root, network bool, back func(string, []byte) error) (Outcome, error) {
		data, _ := files.ReadFile("src/a.go")
		if command != "kur" || !network || back != nil || !strings.HasPrefix(string(data), "bir") {
			t.Errorf("%q %v %q", command, network, data)
		}
		return Outcome{}, nil
	}
	if err := l.Prepare(ctx, store.LocalUserID, l.w.ID); err != nil {
		t.Fatal(err)
	}
	l.wg.Wait()
	if s := l.state(); s.SetupAt.Status != "done" {
		t.Fatalf("%+v", s.SetupAt)
	}
}

func TestBroadFolderAndPrune(t *testing.T) {
	l := start(t)
	if _, err := l.Create(ctx, store.Workspace{UserID: store.LocalUserID, Folder: filepath.Dir(l.dir)}, "m"); !errors.Is(err, knowledge.ErrFolderTooBroad) {
		t.Fatal(err)
	}
	gone := filepath.Join(l.dir, strings.Repeat("A", len(l.w.ID)))
	if err := os.MkdirAll(gone, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := l.Prune(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(gone); err == nil {
		t.Fatal("sahipsiz kopya kaldı")
	}
	if len(l.state().Changes) != 0 {
		t.Fatal("kullanılan alan silindi")
	}
}

func TestDiff(t *testing.T) {
	out, added, removed := diff("1\n2\n3\n4\n5\n6\n7\n8\n9\n", "1\n2\n3\n4\n5\nx\n7\n8\n9\n")
	var b strings.Builder
	for _, l := range out {
		b.WriteString(l.Op + l.Text + "|")
	}
	if added != 1 || removed != 1 || b.String() != "@| 3| 4| 5|-6|+x| 7| 8| 9|" {
		t.Fatal(b.String())
	}
}

package sandbox

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/store"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/tools"
)

var ctx = context.Background()

func setup(t *testing.T) (*Service, *store.Store, tools.Call) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "hub.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	chat, err := st.CreateChat(ctx, store.LocalUserID, "m")
	if err != nil {
		t.Fatal(err)
	}
	return New(st, nil), st, tools.Call{UserID: store.LocalUserID, ChatID: chat.ID, Args: json.RawMessage(`{"code":"print(1)"}`)}
}

func attach(t *testing.T, st *store.Store, chatID, name string, data []byte) {
	t.Helper()
	f, err := st.AddFile(ctx, store.LocalUserID, name, int64(len(data)), []store.FilePart{{Label: "satır 1-1", Text: "metin"}}, data)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.StartTurnWith(ctx, store.LocalUserID, chatID, "soru", "m", store.Attachments{Files: []string{f.ID}}); err != nil {
		t.Fatal(err)
	}
}

// screen işi alıp verilen sonucu gönderen sahte ekrandır.
func screen(t *testing.T, s *Service, out Outcome) <-chan Job {
	t.Helper()
	wake, stop := s.Watch()
	got := make(chan Job, 1)
	go func() {
		defer stop()
		<-wake
		id := s.Waiting(store.LocalUserID)[0]
		job, err := s.Claim(store.LocalUserID, id)
		if err != nil {
			t.Error(err)
		}
		if _, err := s.Claim(store.LocalUserID, id); !errors.Is(err, ErrTaken) {
			t.Error("iş iki ekrana verildi")
		}
		if err := s.Finish(store.LocalUserID, id, out); err != nil {
			t.Error(err)
		}
		if err := s.Finish(store.LocalUserID, id, out); !errors.Is(err, ErrTaken) {
			t.Error("ikinci sonuç kabul edildi")
		}
		got <- job
	}()
	return got
}

func TestJobGetsFilesAndReturnsResults(t *testing.T) {
	s, st, call := setup(t)
	x := excelize.NewFile()
	_ = x.SetSheetRow("Sheet1", "A1", &[]any{"Ay", "Tutar", "Not"})
	_ = x.SetSheetRow("Sheet1", "A2", &[]any{"Ocak", 1250.5})
	b, _ := x.WriteToBuffer()
	attach(t, st, call.ChatID, "satış.xlsx", b.Bytes())
	png := []byte("\x89PNG\r\n\x1a\n0000")
	got := screen(t, s, Outcome{Output: "1\n", Files: []File{{"../g.png", png}, {"sayfa.html", []byte("<script>")}, {"boş.txt", nil}}})
	tool := s.Tool()
	if d := tool.Describe(ctx, call); !strings.Contains(d, "satış.xlsx") || !strings.Contains(d, "pandas ve matplotlib yok") {
		t.Fatal(d)
	}
	res, err := tool.Run(ctx, call)
	if err != nil {
		t.Fatal(err)
	}
	job := <-got
	if len(job.Files) != 2 || job.Files[1].Name != "satış.csv" || string(job.Files[1].Data) != "Ay,Tutar,Not\nOcak,1250.5,\n" {
		t.Fatalf("%+v", job)
	}
	if len(res.Files) != 2 || res.Files[0].Name != "g.png" || res.Files[0].Mime != "image/png" || res.Files[1].Mime != "application/octet-stream" || !strings.Contains(res.Text, "g.png") {
		t.Fatalf("%+v", res)
	}
}

func TestCodeErrorGoesBackToTheModel(t *testing.T) {
	s, _, call := setup(t)
	screen(t, s, Outcome{Error: strings.Repeat("x", 9000) + "ZeroDivisionError"})
	if _, err := s.Tool().Run(ctx, call); err == nil || !strings.HasSuffix(err.Error(), "ZeroDivisionError") || len(err.Error()) > 3100 {
		t.Fatal(err)
	}
}

func TestNoScreen(t *testing.T) {
	s, _, call := setup(t)
	s.screenWait = time.Millisecond
	if _, err := s.Tool().Run(ctx, call); !errors.Is(err, errNoScreen) {
		t.Fatal(err)
	}
	if len(s.Waiting(store.LocalUserID)) != 0 {
		t.Fatal("biten iş hâlâ bekliyor")
	}
}

// Paketler programla gelen Pyodide sürümüne ait olmalı.
func TestPackagesMatchTheRuntime(t *testing.T) {
	raw, err := os.ReadFile("../../../web/package.json")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`"pyodide": "([^"]+)"`).FindSubmatch(raw)
	if m == nil || !strings.Contains(pyodide, "/v"+string(m[1])+"/") {
		t.Fatalf("%s, %s", m, pyodide)
	}
}

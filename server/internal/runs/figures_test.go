package runs

import (
	"fmt"
	"strings"
	"testing"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/engine"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/store"
)

func salesCSV(rows int) (string, int) {
	var b strings.Builder
	b.WriteString("urun;tutar\n")
	sum := 0
	for i := 1; i <= rows; i++ {
		fmt.Fprintf(&b, "u%d;%d\n", i, i*7)
		sum += i * 7
	}
	return b.String(), sum
}

func addTable(t *testing.T, s *store.Store, text string) store.File {
	t.Helper()
	var parts []store.FilePart
	lines := strings.Split(strings.TrimSpace(text), "\n")
	for i := 0; i < len(lines); i += 20 {
		parts = append(parts, store.FilePart{Label: fmt.Sprintf("satır %d", i+1), Text: strings.Join(lines[i:min(len(lines), i+20)], "\n")})
	}
	f, err := s.AddFile(ctx, store.LocalUserID, "satis.csv", int64(len(text)), parts, []byte(text))
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func TestTotalsAreComputedWithoutTools(t *testing.T) {
	for _, rows := range []int{10, 5000} { // ikincisi bağlama sığmaz, parça parça okunur
		m, s, _, chat := setup(t)
		e := &replyEngine{reply: func(engine.ChatRequest) string { return "Toplam [1]" }}
		m.engine = e
		text, sum := salesCSV(rows)
		f := addTable(t, s, text)
		turn, err := m.SendWith(ctx, store.LocalUserID, chat, "toplam tutar?", "m", store.Attachments{Files: []string{f.ID}})
		if err != nil {
			t.Fatal(err)
		}
		waitStatus(t, s, turn.RunID, store.StatusComplete)
		last := e.asked[len(e.asked)-1]
		want := fmt.Sprintf("toplam %d,", sum)
		if got := lastText(last); !strings.Contains(got, want) || !strings.Contains(got, "[1] satis.csv, program hesabı") {
			t.Fatalf("%d satır: %q yok: %.600s", rows, want, got)
		}
		size := last.MaxTokens
		for _, x := range last.Messages {
			size += EstimateTokens(x.Content)
		}
		if size > 8192 {
			t.Errorf("bağlam aşıldı: %d", size)
		}
		path, _ := s.ActivePath(ctx, store.LocalUserID, chat)
		if src := path[1].Sources; len(src) != 1 || src[0].N != 1 || !strings.Contains(src[0].Text, want) {
			t.Fatalf("kullanıcı hesabı göremiyor: %+v", src)
		}
	}
}

func TestPoolTablesAreComputedToo(t *testing.T) {
	find := &fakeSearch{}
	m, s, e, chat := knowledgeChat(t, find)
	text, sum := salesCSV(30)
	f := addTable(t, s, text)
	find.hits = []store.PartHit{{FileID: f.ID, Name: "satis.csv", Label: "satır 1", Text: "u1;7"}, {FileID: f.ID, Name: "satis.csv", Label: "satır 21", Text: "u21;147"}}
	waitStatus(t, s, send(t, m, chat, "toplam tutar kaç lira").RunID, store.StatusComplete)
	if got := lastText(e.asked[0]); !strings.Contains(got, "[3] satis.csv, program hesabı") || !strings.Contains(got, fmt.Sprintf("toplam %d,", sum)) {
		t.Fatal(got)
	}
	path, _ := s.ActivePath(ctx, store.LocalUserID, chat)
	if len(path[1].Sources) != 3 {
		t.Fatalf("%+v", path[1].Sources)
	}
}

func TestFiguresAreCutAtLineEnds(t *testing.T) {
	if got := wholeLines("toplam 100\ntoplam 123456789", 16); got != "toplam 100" {
		t.Fatalf("%q", got)
	}
}

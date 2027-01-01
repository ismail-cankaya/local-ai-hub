package schedule

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/engine"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/jobs"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/runs"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/store"
)

var ctx = context.Background()

type mouth struct{ engine.Engine }

func (mouth) Models(context.Context) ([]engine.Model, error) {
	return []engine.Model{{Name: "m"}}, nil
}

func (mouth) Chat(_ context.Context, r engine.ChatRequest, on func(string)) (engine.Result, error) {
	if r.Format != nil {
		on(`{"steps":["Yap"]}`)
	} else {
		on("tamam")
	}
	return engine.Result{}, nil
}

type clock struct {
	*testing.T
	*Service
	st *store.Store
	at time.Time
}

func start(t *testing.T) *clock {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "hub.db"))
	if err != nil {
		t.Fatal(err)
	}
	r := runs.New(st, mouth{}, runs.Options{ContextTokens: 8192, FlushEvery: time.Millisecond})
	j := jobs.NewManager(st, r, mouth{}, jobs.Options{RetryIn: time.Millisecond})
	t.Cleanup(func() { j.Shutdown(); r.Shutdown(); st.Close() })
	c := &clock{T: t, st: st, Service: New(st, j), at: time.Now()}
	c.now = func() time.Time { return c.at }
	return c
}

func (c *clock) add(x store.Schedule) store.Schedule {
	c.Helper()
	x.UserID, x.Goal, x.Model, x.Minutes, x.Calls = store.LocalUserID, "Özet", "m", 5, 5
	x, err := c.Add(ctx, x)
	if err != nil {
		c.Fatal(err)
	}
	return x
}

// tick bir kez bakar, başlayan görevlerin bitmesini bekler ve bütün görevleri verir.
func (c *clock) tick() []store.Job {
	c.Helper()
	c.check(ctx)
	for deadline := time.Now().Add(20 * time.Second); c.jobs.Active(); time.Sleep(2 * time.Millisecond) {
		if time.Now().After(deadline) {
			c.Fatal("görev bitmedi")
		}
	}
	list, err := c.st.Jobs(ctx, store.LocalUserID)
	if err != nil {
		c.Fatal(err)
	}
	return list
}

func TestMissedRunHappensOnceAndSaysItIsLate(t *testing.T) {
	c := start(t)
	// Zaman üç gün önce kaçmış olsun: görev o zaman kurulur, servis şimdi bakar.
	real := c.at
	c.at = real.AddDate(0, 0, -4)
	x := c.add(store.Schedule{Kind: store.Weekly, Minute: 8 * 60, Weekdays: allDays})
	c.at = real
	list := c.tick()
	if len(list) != 1 || list[0].Status != store.JobComplete || list[0].DueAt != x.NextAt {
		t.Fatalf("%+v", list)
	}
	if len(c.tick()) != 1 {
		t.Fatal("kaçan görev birden çok çalıştı")
	}
	x, _ = c.st.Schedule(ctx, store.LocalUserID, x.ID)
	if at := time.UnixMilli(x.NextAt); !at.After(real) || at.Hour() != 8 || at.Sub(real) > 25*time.Hour || !x.Enabled || x.LastChat != list[0].ChatID {
		t.Fatalf("%+v", x)
	}
	n, _, err := c.st.NotificationsAfter(ctx, store.LocalUserID, 0)
	if err != nil || len(n) != 1 || !strings.Contains(n[0].Body, "geç başladı") {
		t.Fatalf("%+v %v", n, err)
	}
}

func TestOnceRunsOnTimeAndTurnsOff(t *testing.T) {
	c := start(t)
	if _, err := c.Add(ctx, store.Schedule{Kind: store.Once, Goal: "x", Minutes: 1, Calls: 1, NextAt: c.at.UnixMilli() - 1}); !errors.Is(err, ErrInput) {
		t.Fatal(err)
	}
	x := c.add(store.Schedule{Kind: store.Once, NextAt: c.at.Add(time.Minute).UnixMilli(), AllowWeb: true})
	if len(c.tick()) != 0 {
		t.Fatal("erken çalıştı")
	}
	c.at = c.at.Add(2 * time.Minute)
	list := c.tick()
	if len(list) != 1 || list[0].Late() {
		t.Fatalf("%+v", list)
	}
	if ok, _ := c.st.ToolGranted(ctx, list[0].ChatID, "web_search"); !ok {
		t.Fatal("web izni verilmedi")
	}
	if x, _ = c.st.Schedule(ctx, store.LocalUserID, x.ID); x.Enabled || x.NextAt != 0 {
		t.Fatalf("%+v", x)
	}
	if err := c.Enable(ctx, store.LocalUserID, x.ID, true); !errors.Is(err, ErrInput) {
		t.Fatal(err)
	}
}

func TestSameMomentNeverRunsTwice(t *testing.T) {
	c := start(t)
	x := c.add(store.Schedule{Kind: store.Weekly, Minute: 8 * 60, Weekdays: allDays})
	c.at = time.UnixMilli(x.NextAt).Add(time.Minute)
	c.tick()
	// Görev açıldıktan sonra, sıradaki an yazılmadan kapanmış gibi.
	if err := c.st.SetSchedule(ctx, x); err != nil {
		t.Fatal(err)
	}
	if len(c.tick()) != 1 {
		t.Fatal("aynı zaman iki kez çalıştı")
	}
}

func TestUnfinishedRunIsNotDoubled(t *testing.T) {
	c := start(t)
	x := c.add(store.Schedule{Kind: store.Weekly, Minute: 8 * 60, Weekdays: allDays})
	c.at = time.UnixMilli(x.NextAt).Add(time.Minute)
	j := c.tick()[0]
	if err := c.st.SetJob(ctx, j.ID, store.JobPaused, "time"); err != nil {
		t.Fatal(err)
	}
	c.at = c.at.AddDate(0, 0, 1)
	if len(c.tick()) != 1 {
		t.Fatal("bitmeyen görevin üstüne yenisi açıldı")
	}
	if x, _ = c.st.Schedule(ctx, store.LocalUserID, x.ID); x.Note != "busy" || x.NextAt <= c.at.UnixMilli() {
		t.Fatalf("%+v", x)
	}
}

func TestWeekdaysAndDaylightSaving(t *testing.T) {
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Skip(err)
	}
	monday := store.Schedule{Minute: 8 * 60, Weekdays: 1 << 1}
	// 2027-03-27 cumartesi; saatler 28 Mart'ta ileri alınır.
	at := next(monday, time.Date(2027, 3, 27, 12, 0, 0, 0, berlin))
	if at.Format("2006-01-02 15:04 MST") != "2027-03-29 08:00 CEST" {
		t.Fatal(at)
	}
	if again := next(monday, at); again.Sub(at) != 7*24*time.Hour {
		t.Fatal(again)
	}
}

func TestNewFileStartsJob(t *testing.T) {
	c := start(t)
	dir := t.TempDir()
	write := func(name, text string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("eski.txt", "eski")
	x := c.add(store.Schedule{Kind: store.OnFile, Folder: dir, AllowWeb: true})
	if x.AllowWeb {
		t.Fatal("dosya görevi webe baştan izinli olamaz")
	}
	c.tick()
	if len(c.tick()) != 0 {
		t.Fatal("kurulumdan önceki dosya görev başlattı")
	}
	write("a.txt", "yarım")
	c.tick()
	write("a.txt", "tamamı yazıldı")
	write("b.txt", "ikinci")
	write("c.exe", "tanınmayan")
	if len(c.tick()) != 0 {
		t.Fatal("dosya oturmadan görev başladı")
	}
	if list := c.tick(); len(list) != 1 || !strings.HasSuffix(list[0].Goal, "a.txt") {
		t.Fatalf("%+v", list)
	}
	list := c.tick()
	if len(list) != 2 || !strings.HasSuffix(list[0].Goal, "b.txt") || len(c.tick()) != 2 {
		t.Fatalf("%+v", list)
	}
	path, err := c.st.ActivePath(ctx, store.LocalUserID, list[1].ChatID)
	if err != nil || len(path[0].Files) != 1 {
		t.Fatal(err, path)
	}
	if _, parts, _ := c.st.ReadFile(ctx, store.LocalUserID, path[0].Files[0].ID); len(parts) != 1 || parts[0].Text != "tamamı yazıldı" {
		t.Fatal(parts)
	}

	if err := os.Rename(dir, dir+"-yok"); err != nil {
		t.Fatal(err)
	}
	c.tick()
	if x, _ = c.st.Schedule(ctx, store.LocalUserID, x.ID); x.Note != "folder_missing" || !x.Enabled {
		t.Fatalf("%+v", x)
	}
	raw, _ := json.Marshal(x)
	if strings.Contains(string(raw), "UserID") {
		t.Fatal(string(raw))
	}
}

func (c *clock) edit(x store.Schedule) store.Schedule {
	c.Helper()
	x.UserID = store.LocalUserID
	if _, err := c.Edit(ctx, x); err != nil {
		c.Fatal(err)
	}
	got, err := c.st.Schedule(ctx, store.LocalUserID, x.ID)
	if err != nil {
		c.Fatal(err)
	}
	return got
}

func TestEditKeepsStateAndMovesTime(t *testing.T) {
	c := start(t)
	x := c.add(store.Schedule{Kind: store.Weekly, Minute: 8 * 60, Weekdays: allDays})
	if err := c.Enable(ctx, store.LocalUserID, x.ID, false); err != nil {
		t.Fatal(err)
	}
	x.Goal, x.Minute = "Haber", 9*60
	got := c.edit(x)
	if got.Goal != "Haber" || got.Enabled || time.UnixMilli(got.NextAt).Hour() != 9 {
		t.Fatalf("%+v", got)
	}
	// Çalışıp bitmiş tek seferlik görev yeni zamanıyla yeniden çalışır.
	x.Kind, x.NextAt = store.Once, c.at.Add(time.Minute).UnixMilli()
	x = c.edit(x)
	if err := c.Enable(ctx, store.LocalUserID, x.ID, true); err != nil {
		t.Fatal(err)
	}
	c.at = c.at.Add(2 * time.Minute)
	if len(c.tick()) != 1 {
		t.Fatal("düzenlenen görev çalışmadı")
	}
	x.NextAt = c.at.Add(time.Minute).UnixMilli()
	if x = c.edit(x); !x.Enabled || x.LastChat == "" {
		t.Fatalf("%+v", x)
	}
	c.at = c.at.Add(2 * time.Minute)
	if len(c.tick()) != 2 {
		t.Fatal("yeniden kurulan görev çalışmadı")
	}
	x.UserID = "baskasi"
	if _, err := c.Edit(ctx, x); !errors.Is(err, store.ErrNotFound) {
		t.Fatal(err)
	}
}

func TestEditingFolderJobLosesNoFile(t *testing.T) {
	c := start(t)
	dir, other := t.TempDir(), t.TempDir()
	put := func(dir, name string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(name), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	put(other, "eski.txt")
	x := c.add(store.Schedule{Kind: store.OnFile, Folder: dir})
	put(dir, "yeni.txt")
	x.Goal = "Başka"
	x = c.edit(x)
	c.tick()
	if list := c.tick(); len(list) != 1 || !strings.Contains(list[0].Goal, "yeni.txt") {
		t.Fatalf("%+v", list)
	}
	x.Folder = other
	c.edit(x)
	c.tick()
	if len(c.tick()) != 1 {
		t.Fatal("klasör değişince eski dosyalar yeni sayıldı")
	}
}

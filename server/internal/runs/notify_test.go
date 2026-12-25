package runs

import (
	"testing"
	"time"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/store"
)

func notifications(t *testing.T, s *store.Store) []store.Notification {
	t.Helper()
	list, _, err := s.NotificationsAfter(ctx, store.LocalUserID, 0)
	if err != nil {
		t.Fatal(err)
	}
	return list
}

func TestLongRunLeavesNotification(t *testing.T) {
	m, s, e, chatID := setup(t)
	m.opts.NotifyAfter = 30 * time.Millisecond
	send(t, m, chatID, "uzun iş")
	e.parts <- "ilk **satır**"
	time.Sleep(40 * time.Millisecond)
	close(e.parts)
	m.wg.Wait()
	list := notifications(t, s)
	if len(list) != 1 || list[0].ChatID != chatID || list[0].Title != "uzun iş" || list[0].Body != "ilk **satır**" || list[0].Status != store.StatusComplete || list[0].Model != "m" {
		t.Fatalf("bildirim: %+v", list)
	}
	if m.Active() {
		t.Error("iş bitti, süren iş görünmemeli")
	}
}

func TestShortAndCancelledRunsAreSilent(t *testing.T) {
	m, s, e, chatID := setup(t)
	m.opts.NotifyAfter = time.Hour
	send(t, m, chatID, "kısa")
	if !m.Active() {
		t.Error("süren iş görünmeli")
	}
	close(e.parts)
	m.wg.Wait()

	m.opts.NotifyAfter = time.Nanosecond
	e.parts = make(chan string)
	m.Cancel(send(t, m, chatID, "durdurulan").RunID)
	m.wg.Wait()
	if list := notifications(t, s); len(list) != 0 {
		t.Errorf("bildirim olmamalı: %+v", list)
	}
}

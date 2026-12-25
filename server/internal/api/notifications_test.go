package api

import (
	"testing"
	"time"
)

func TestNotificationsWaitForRunToEnd(t *testing.T) {
	block := &blockingEngine{started: make(chan struct{}), release: make(chan struct{})}
	h := chatServerWith(t, block, time.Hour)
	first := call(t, h, "GET", "/api/v1/notifications", "", 200)
	if first["running"] != false || len(first["notifications"].([]any)) != 0 {
		t.Fatalf("ilk istek yalnızca sırayı vermeli: %v", first)
	}
	chat := call(t, h, "POST", "/api/v1/chats", `{"model":"m"}`, 201)["chat"].(map[string]any)["id"].(string)
	call(t, h, "POST", "/api/v1/chats/"+chat+"/messages", `{"content":"soru","model":"m","notify":true}`, 202)
	<-block.started
	if got := call(t, h, "GET", "/api/v1/notifications?after=0", "", 200); got["running"] != true {
		t.Fatalf("süren iş bildirilmeli: %v", got)
	}
	time.AfterFunc(50*time.Millisecond, func() { close(block.release) })
	got := call(t, h, "GET", "/api/v1/notifications?after=0&wait=10", "", 200)
	list := got["notifications"].([]any)
	if len(list) != 1 || list[0].(map[string]any)["chatId"] != chat || got["last"] != list[0].(map[string]any)["id"] {
		t.Fatalf("bekleyen istek bildirimle dönmeli: %v", got)
	}
	start := time.Now()
	if got := call(t, h, "GET", "/api/v1/notifications?after=1&wait=10", "", 200); got["running"] != false || time.Since(start) > 5*time.Second {
		t.Fatalf("iş bitince bekleme de bitmeli: %v", got)
	}
	call(t, h, "GET", "/api/v1/notifications?after=x", "", 400)
}

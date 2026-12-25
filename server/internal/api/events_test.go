package api

import (
	"bufio"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestEventsStreamMissedAndNewChanges(t *testing.T) {
	srv := httptest.NewServer(chatServer(t, echoEngine{}))
	defer srv.Close()
	post := func(path, body string) string {
		r, err := http.Post(srv.URL+path, "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		defer r.Body.Close()
		line, _ := bufio.NewReader(r.Body).ReadString('\n')
		return line
	}
	newChat := func(text string) string {
		_, rest, _ := strings.Cut(post("/api/v1/chats", `{"model":"m"}`), `"id":"`)
		id, _, _ := strings.Cut(rest, `"`)
		post("/api/v1/chats/"+id+"/messages", `{"content":"`+text+`","model":"m"}`)
		return id
	}
	first := newChat("a")

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	r, _ := http.NewRequestWithContext(ctx, "GET", srv.URL+"/api/v1/events?after=0", nil)
	resp, err := http.DefaultClient.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	lines := bufio.NewScanner(resp.Body)
	expect := func(id string) {
		t.Helper()
		for lines.Scan() {
			if strings.HasPrefix(lines.Text(), "data: ") && strings.Contains(lines.Text(), id) {
				return
			}
		}
		t.Fatalf("%s için olay gelmedi", id)
	}
	expect(first)
	expect(newChat("b"))
}

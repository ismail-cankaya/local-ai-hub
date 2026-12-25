package api

import (
	"testing"
	"time"
)

func TestJobEndpoints(t *testing.T) {
	h := chatServer(t, echoEngine{})
	call(t, h, "POST", "/api/v1/jobs", `{"goal":" ","model":"m","minutes":5,"calls":5}`, 400)
	call(t, h, "POST", "/api/v1/jobs", `{"goal":"x","model":"m"}`, 400) // sınırsız görev olmaz
	job := call(t, h, "POST", "/api/v1/jobs", `{"goal":"Rapor yaz","model":"m","minutes":5,"calls":5}`, 200)["job"].(map[string]any)
	// Yankı motoru JSON yazmaz: plan çıkmaz, görev nedeniyle durur.
	for range 1000 {
		job = call(t, h, "GET", "/api/v1/jobs", "", 200)["jobs"].([]any)[0].(map[string]any)
		if job["status"] == "failed" {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if job["reason"] != "plan_failed" {
		t.Fatal(job)
	}
	chat := call(t, h, "GET", "/api/v1/chats/"+job["chatId"].(string), "", 200)
	if chat["job"].(map[string]any)["id"] != job["id"] || chat["chat"].(map[string]any)["title"] != "Rapor yaz" {
		t.Fatal(chat)
	}
	call(t, h, "POST", "/api/v1/jobs/"+job["id"].(string), `{"action":"approve"}`, 409)
	call(t, h, "POST", "/api/v1/jobs/yok", `{"action":"cancel"}`, 404)
	if got := call(t, h, "POST", "/api/v1/jobs/"+job["id"].(string), `{"action":"cancel"}`, 200)["job"].(map[string]any); got["status"] != "cancelled" {
		t.Fatal(got)
	}
}

package api

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func waitIdle(t *testing.T, check func() bool) {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		if check() {
			return
		}
	}
	t.Fatal("beklenen duruma gelinmedi")
}

func TestOrganizeEndpoints(t *testing.T) {
	h := chatServer(t, echoEngine{})
	folder := call(t, h, "POST", "/api/v1/folders", `{"name":"Okul"}`, 200)["folder"].(map[string]any)["id"].(string)
	id := call(t, h, "POST", "/api/v1/chats", `{"model":"m"}`, 201)["chat"].(map[string]any)["id"].(string)
	call(t, h, "POST", "/api/v1/chats/"+id+"/messages", `{"content":"Zürafa sorusu","model":"m"}`, 202)
	messages := func() []any { return call(t, h, "GET", "/api/v1/chats/"+id, "", 200)["messages"].([]any) }
	waitIdle(t, func() bool { return messages()[1].(map[string]any)["status"] != "running" })

	call(t, h, "PATCH", "/api/v1/chats/"+id, `{"title":"Hayvanlar","pinned":true,"folderId":"`+folder+`","tags":["doğa"]}`, 200)
	hits := call(t, h, "GET", "/api/v1/search?q=zurafa", "", 200)["hits"].([]any)
	if len(hits) != 1 {
		t.Fatalf("%v", hits)
	}
	question := messages()[0].(map[string]any)["id"].(string)
	call(t, h, "POST", "/api/v1/chats/"+id+"/messages", `{"content":"Fil sorusu","model":"m","editOf":"`+question+`"}`, 202)
	waitIdle(t, func() bool { return messages()[1].(map[string]any)["status"] != "running" })
	if got := messages()[0].(map[string]any)["content"]; got != "Fil sorusu" {
		t.Fatalf("%v", got)
	}
	call(t, h, "POST", "/api/v1/chats/"+id+"/branch", `{"messageId":"`+question+`"}`, 200)

	w := do(h, "GET", "/api/v1/chats/"+id+"/export", "", nil)
	if w.Code != 200 || !strings.HasPrefix(w.Body.String(), "# Hayvanlar\n") || !strings.Contains(w.Body.String(), "Zürafa sorusu") {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	if d := w.Header().Get("Content-Disposition"); !strings.Contains(d, "attachment") || !strings.Contains(d, ".md") {
		t.Fatalf("%q", d)
	}

	if w := do(h, "GET", "/api/v1/chats/"+id+"/export?format=docx", "", nil); w.Code != 200 || !strings.HasPrefix(w.Body.String(), "PK") {
		t.Fatal(w.Code)
	}

	call(t, h, "DELETE", "/api/v1/chats/"+id, `{}`, 200)
	if l := call(t, h, "GET", "/api/v1/trash", "", 200)["chats"].([]any); len(l) != 1 {
		t.Fatalf("%v", l)
	}
	call(t, h, "POST", "/api/v1/trash/"+id+"/restore", `{}`, 200)
	call(t, h, "DELETE", "/api/v1/trash/"+id, `{}`, 404)
	call(t, h, "DELETE", "/api/v1/chats/"+id, `{}`, 200)
	call(t, h, "DELETE", "/api/v1/trash/"+id, `{}`, 200)
	call(t, h, "GET", "/api/v1/chats/"+id, "", 404)
	call(t, h, "DELETE", "/api/v1/folders/"+folder, `{}`, 200)
}

func TestAssistantAndPromptEndpoints(t *testing.T) {
	h := chatServer(t, echoEngine{})
	a := call(t, h, "POST", "/api/v1/assistants", `{"name":"PHP öğretmeni","instructions":"PHP anlat","model":""}`, 200)["assistants"].([]any)[0].(map[string]any)
	id := a["id"].(string)
	chat := call(t, h, "POST", "/api/v1/chats", `{"model":"m","assistantId":"`+id+`"}`, 201)["chat"].(map[string]any)
	if chat["assistantId"] != id {
		t.Fatalf("%v", chat)
	}
	call(t, h, "POST", "/api/v1/chats", `{"model":"m","assistantId":"yok"}`, 404)
	call(t, h, "POST", "/api/v1/assistants", `{"name":" ","instructions":"x"}`, 400)
	long, _ := json.Marshal(map[string]string{"name": "a", "instructions": strings.Repeat("a", 5000)})
	call(t, h, "POST", "/api/v1/assistants", string(long), 400)
	call(t, h, "POST", "/api/v1/instructions", `{"text":"Kısa yaz"}`, 200)
	if got := call(t, h, "GET", "/api/v1/instructions", "", 200)["text"]; got != "Kısa yaz" {
		t.Fatalf("%v", got)
	}
	p := call(t, h, "POST", "/api/v1/prompts", `{"title":"Özet","content":"Özetle:"}`, 200)["prompts"].([]any)[0].(map[string]any)["id"].(string)
	call(t, h, "DELETE", "/api/v1/prompts/"+p, `{}`, 200)
	call(t, h, "DELETE", "/api/v1/assistants/"+id, `{}`, 200)
}

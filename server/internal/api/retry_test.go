package api

import "testing"

func TestRepeatedRequestsAreStoredOnce(t *testing.T) {
	h := chatServer(t, echoEngine{})
	const chat, msg = "AAAAAAAAAAAAAAAAAAAAAAAAAA", "BBBBBBBBBBBBBBBBBBBBBBBBBB"
	for range 2 {
		if got := call(t, h, "POST", "/api/v1/chats", `{"model":"m","id":"`+chat+`"}`, 201)["chat"].(map[string]any); got["id"] != chat {
			t.Fatalf("%v", got)
		}
	}
	send := `{"content":"bir kez","model":"m","id":"` + msg + `"}`
	call(t, h, "POST", "/api/v1/chats/"+chat+"/messages", send, 202)
	// Cevap sürerken de bitince de yinelenen istek yeni mesaj açmaz.
	for range 2 {
		if got := call(t, h, "POST", "/api/v1/chats/"+chat+"/messages", send, 200); got["duplicate"] != true {
			t.Fatalf("%v", got)
		}
	}
	if n := len(call(t, h, "GET", "/api/v1/chats/"+chat, "", 200)["messages"].([]any)); n != 2 {
		t.Fatalf("%d mesaj", n)
	}
	call(t, h, "POST", "/api/v1/chats", `{"model":"m","id":"../x"}`, 400)
	call(t, h, "POST", "/api/v1/chats/"+chat+"/messages", `{"content":"x","model":"m","id":"kısa"}`, 400)
}

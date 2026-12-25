package api

import "testing"

func TestMemoryEndpoints(t *testing.T) {
	h := chatServer(t, echoEngine{})
	got := call(t, h, "POST", "/api/v1/memories", `{"text":"Kısa cevap severim"}`, 200)
	m := got["memories"].([]any)[0].(map[string]any)
	if got["suggest"] != true || m["text"] != "Kısa cevap severim" {
		t.Fatalf("%v", got)
	}
	if got := call(t, h, "POST", "/api/v1/memories/settings", `{"suggest":false}`, 200); got["suggest"] != false {
		t.Fatalf("%v", got)
	}
	if got := call(t, h, "DELETE", "/api/v1/memories/"+m["id"].(string), `{}`, 200); len(got["memories"].([]any)) != 0 {
		t.Fatalf("%v", got)
	}
	if c := errorCode(call(t, h, "POST", "/api/v1/memories", `{"text":""}`, 400)); c != "text_required" {
		t.Fatalf("%v", c)
	}
}

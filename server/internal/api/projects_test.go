package api

import "testing"

func TestProjectLifecycle(t *testing.T) {
	h := chatServer(t, echoEngine{})
	p := call(t, h, "POST", "/api/v1/projects", `{"name":"Tez","instructions":"Kısa yaz","model":"m"}`, 200)["project"].(map[string]any)
	id := p["id"].(string)
	call(t, h, "POST", "/api/v1/chats", `{"model":"m","projectId":"`+id+`"}`, 201)
	call(t, h, "POST", "/api/v1/projects", `{"id":"`+id+`","name":"Tez 2","instructions":""}`, 200)
	if l := call(t, h, "GET", "/api/v1/projects", "", 200)["projects"].([]any); len(l) != 1 || l[0].(map[string]any)["name"] != "Tez 2" {
		t.Fatalf("%v", l)
	}
	call(t, h, "GET", "/api/v1/collections/"+p["collectionId"].(string), "", 200)
	call(t, h, "DELETE", "/api/v1/projects/"+id, `{}`, 200)
	if c := errorCode(call(t, h, "POST", "/api/v1/projects", `{"name":" "}`, 400)); c != "text_required" {
		t.Fatalf("%v", c)
	}
}

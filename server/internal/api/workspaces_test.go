package api

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestWorkspaceEndpoints(t *testing.T) {
	h := chatServer(t, echoEngine{})
	folder := t.TempDir()
	if err := os.WriteFile(filepath.Join(folder, "a.txt"), []byte("a"), 0o600); err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(map[string]string{"folder": folder, "model": "m", "test": "true"})
	x := call(t, h, "POST", "/api/v1/workspaces", string(body), 200)["workspace"].(map[string]any)
	chat := call(t, h, "GET", "/api/v1/chats/"+x["chatId"].(string), "", 200)
	if chat["workspaceId"] != x["id"] {
		t.Fatal(chat)
	}
	path := "/api/v1/workspaces/" + x["id"].(string)
	state := call(t, h, "GET", path, "", 200)
	if len(state["workspace"].(map[string]any)["changes"].([]any)) != 0 || state["env"].(map[string]any)["status"] == "ready" {
		t.Fatal(state)
	}
	call(t, h, "POST", path+"/apply", `{"files":[]}`, 400)
	call(t, h, "POST", path+"/apply", `{"files":[{"path":"a.txt","hash":"eski"}]}`, 409)
	call(t, h, "PATCH", path, `{"setup":"kur","test":"dene"}`, 200)
	call(t, h, "POST", path+"/setup", `{}`, 409) // ortam kurulu değil
	call(t, h, "POST", "/api/v1/workspaces", `{"folder":"C:\\","model":"m"}`, 400)
	call(t, h, "POST", "/api/v1/workspace-env", `{"languages":["x"]}`, 400)
	call(t, h, "GET", "/api/v1/workspaces/yok", "", 404)
}

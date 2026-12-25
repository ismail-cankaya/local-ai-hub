package api

import (
	"encoding/base64"
	"testing"
)

func TestFileUploadReadAndErrors(t *testing.T) {
	h := chatServer(t, echoEngine{})
	up := func(name, data string, code int) map[string]any {
		return call(t, h, "POST", "/api/v1/files", `{"name":"`+name+`","data":"`+base64.StdEncoding.EncodeToString([]byte(data))+`"}`, code)
	}
	f := up("C:\\\\gizli\\\\not.txt", "merhaba", 200)["file"].(map[string]any)
	if f["name"] != "not.txt" || f["parts"] != 1.0 {
		t.Fatalf("%v", f)
	}
	got := call(t, h, "GET", "/api/v1/files/"+f["id"].(string), "", 200)
	if got["parts"].([]any)[0].(map[string]any)["text"] != "merhaba" {
		t.Fatalf("%v", got)
	}
	if c := errorCode(up("a.exe", "MZ\x00", 400)); c != "file_unsupported" {
		t.Errorf("%v", c)
	}
	if c := errorCode(up("a.txt", " ", 400)); c != "file_no_text" {
		t.Errorf("%v", c)
	}
	id := call(t, h, "POST", "/api/v1/chats", `{"model":"m"}`, 201)["chat"].(map[string]any)["id"].(string)
	if c := errorCode(call(t, h, "POST", "/api/v1/chats/"+id+"/messages", `{"content":"a","model":"m","files":["1","2","3","4","5","6"]}`, 400)); c != "too_many_files" {
		t.Errorf("%v", c)
	}
}

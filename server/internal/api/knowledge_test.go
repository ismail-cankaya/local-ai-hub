package api

import (
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCollectionLifecycle(t *testing.T) {
	h := chatServer(t, echoEngine{})
	c := call(t, h, "POST", "/api/v1/collections", `{"name":"Notlar"}`, 200)["collection"].(map[string]any)
	base := "/api/v1/collections/" + c["id"].(string)
	call(t, h, "POST", base+"/files", `{"name":"a.txt","data":"`+base64.StdEncoding.EncodeToString([]byte("elma armut"))+`"}`, 200)
	items := call(t, h, "GET", base, "", 200)["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("%v", items)
	}
	hits := call(t, h, "GET", base+"/search?q=elmalar", "", 200)["hits"].([]any)
	if len(hits) != 1 {
		t.Fatalf("%v", hits)
	}
	call(t, h, "DELETE", base+"/items/"+items[0].(map[string]any)["id"].(string), `{}`, 200)
	call(t, h, "DELETE", base, `{}`, 200)
	if got := errorCode(call(t, h, "POST", "/api/v1/collections", `{"name":"x","folder":"Z:\\yok"}`, 400)); got != "folder_missing" {
		t.Errorf("%v", got)
	}
	if got := errorCode(call(t, h, "POST", "/api/v1/collections", `{"name":"x","folder":"C:\\"}`, 400)); got != "folder_too_broad" {
		t.Errorf("%v", got)
	}
}

func TestRemoteDeviceCannotIndexAFolder(t *testing.T) {
	s := &server{Options{}}
	w := httptest.NewRecorder()
	r, _ := http.NewRequest("POST", "/api/v1/collections", strings.NewReader(`{"name":"x","folder":"C:\\Users"}`))
	s.addCollection(w, r) // çağıran kimliği yok: uzak sayılır
	if w.Code != http.StatusForbidden {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
}

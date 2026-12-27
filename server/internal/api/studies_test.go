package api

import (
	"context"
	"encoding/base64"
	"net/http"
	"strings"
	"testing"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/engine"
)

type studyEngine struct{ echoEngine }

func (studyEngine) Chat(_ context.Context, r engine.ChatRequest, on func(string)) (engine.Result, error) {
	if strings.Contains(r.Messages[0].Content, "özet") {
		on(`{"items":[{"answer":"Su yüz derecede kaynar.","quote":"Su yüz derecede kaynar."}]}`)
	} else {
		on(`{"items":[{"question":"Su kaç derecede kaynar?","answer":"yüz derecede","wrong":["on","elli","iki yüz"],"quote":"Su yüz derecede kaynar."}]}`)
	}
	return engine.Result{}, nil
}

func TestStudyFlow(t *testing.T) {
	x := newHouse(t, studyEngine{})
	file := idIn(call(t, x.h, "POST", "/api/v1/files", `{"name":"not.md","data":"`+base64.StdEncoding.EncodeToString([]byte("Deney. Su yüz derecede kaynar."))+`"}`, 200), "file")
	start := func(kind string) string {
		id := idIn(call(t, x.h, "POST", "/api/v1/studies", `{"fileId":"`+file+`","kind":"`+kind+`","model":"m","count":1}`, 200), "study")
		waitIdle(t, func() bool {
			return call(t, x.h, "GET", "/api/v1/studies/"+id, "", 200)["study"].(map[string]any)["status"] == "complete"
		})
		return id
	}
	id := start("questions")
	path := "/api/v1/studies/" + id
	item := call(t, x.h, "GET", path, "", 200)["items"].([]any)[0].(map[string]any)
	if item["quote"] != "Su yüz derecede kaynar." || len(item["options"].([]any)) != 4 {
		t.Fatal(item)
	}
	call(t, x.h, "POST", path+"/items/1/review", `{"known":true}`, 200)
	call(t, x.h, "POST", path+"/items/9/review", `{"known":true}`, 404)
	if list := call(t, x.h, "GET", "/api/v1/studies", "", 200)["studies"].([]any); list[0].(map[string]any)["due"] != 0.0 {
		t.Fatal(list)
	}
	if text := do(x.h, "GET", path+"/export", "", nil).Body.String(); !strings.Contains(text, "1. Su kaç derecede kaynar?\\\n    A) ") || !strings.Contains(text, "“Su yüz derecede kaynar.”") {
		t.Fatal(text)
	}
	if w := do(x.h, "GET", path+"/speech?n=0", "", nil); w.Code != http.StatusNotFound {
		t.Fatal(w.Code) // yalnızca özet okunur
	}
	summary := start("summary")
	if c := errorCode(call(t, x.h, "GET", "/api/v1/studies/"+summary+"/speech?n=0", "", 409)); c != "voice_missing" {
		t.Fatal(c)
	}
	if c := errorCode(call(t, x.h, "POST", "/api/v1/studies", `{"fileId":"`+file+`","kind":"cards","model":"m","count":99}`, 400)); c != "bad_study" {
		t.Fatal(c)
	}

	// Başka kullanıcı seti göremez, notundan set çıkaramaz.
	_, other := x.join(`{"name":"Ayşe","role":"member"}`)
	x.as(other, "GET", path, "", 404)
	x.as(other, "GET", path+"/export", "", 404)
	x.as(other, "POST", path+"/items/1/review", `{"known":true}`, 404)
	x.as(other, "DELETE", path, `{}`, 404)
	x.as(other, "POST", "/api/v1/studies", `{"fileId":"`+file+`","kind":"cards","model":"m","count":1}`, 404)

	call(t, x.h, "DELETE", path, `{}`, 200)
	call(t, x.h, "GET", path, "", 404)
}

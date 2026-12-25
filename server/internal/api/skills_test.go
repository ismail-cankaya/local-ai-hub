package api

import (
	"strings"
	"testing"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/engine"
)

func TestSkillGoesWithTheQuestionItWasChosenFor(t *testing.T) {
	var got engine.ChatRequest
	x := newHouse(t, appEngine{got: &got})
	skill := call(t, x.h, "POST", "/api/v1/skills", `{"name":"Haftalık rapor","description":"Rapor istenince","steps":"Önce TARİHİ yaz."}`, 200)["skills"].([]any)[0].(map[string]any)["id"].(string)
	chat := idIn(call(t, x.h, "POST", "/api/v1/chats", `{"model":"m"}`, 201), "chat")
	ask := func(path, body string) {
		t.Helper()
		call(t, x.h, "POST", "/api/v1/chats/"+chat+path, body, 202)
		x.idle()
	}
	system := func() string { return got.Messages[0].Content }
	ask("/messages", `{"content":"hazırla","model":"m","skill":"`+skill+`"}`)
	if !strings.Contains(system(), "Haftalık rapor") || !strings.Contains(system(), "Önce TARİHİ yaz.") {
		t.Fatal(system())
	}
	list := call(t, x.h, "GET", "/api/v1/chats/"+chat, "", 200)["messages"].([]any)
	first := list[0].(map[string]any)["id"].(string)
	if list[0].(map[string]any)["skill"] != "Haftalık rapor" {
		t.Fatal(list[0])
	}
	ask("/messages", `{"content":"başka soru","model":"m"}`)
	if strings.Contains(system(), "TARİHİ") {
		t.Fatal("beceri sonraki soruya da girdi")
	}
	// Silinen beceri eski sorunun düzeltmesinde yaşar.
	call(t, x.h, "DELETE", "/api/v1/skills/"+skill, `{}`, 200)
	ask("/messages", `{"content":"yeniden hazırla","model":"m","editOf":"`+first+`"}`)
	if !strings.Contains(system(), "Önce TARİHİ yaz.") {
		t.Fatal(system())
	}
	call(t, x.h, "POST", "/api/v1/chats/"+chat+"/messages", `{"content":"x","model":"m","skill":"`+skill+`"}`, 404)
}

func TestModelMayOnlyOpenAllowedSkills(t *testing.T) {
	var got engine.ChatRequest
	x := newHouse(t, appEngine{got: &got})
	call(t, x.h, "POST", "/api/v1/skills", `{"name":"Gizli","description":"yalnızca ben","steps":"x"}`, 200)
	chat := idIn(call(t, x.h, "POST", "/api/v1/chats", `{"model":"m"}`, 201), "chat")
	offered := func() string {
		t.Helper()
		call(t, x.h, "POST", "/api/v1/chats/"+chat+"/messages", `{"content":"s","model":"m","tools":true}`, 202)
		x.idle()
		for _, s := range got.Tools {
			if s.Name == "use_skill" {
				return s.Description
			}
		}
		return ""
	}
	if offered() != "" {
		t.Fatal("izin verilmeyen beceri modele gösterildi")
	}
	call(t, x.h, "POST", "/api/v1/skills", `{"name":"Rapor","description":"Rapor istenince","steps":"x","auto":true}`, 200)
	if d := offered(); !strings.Contains(d, "Rapor istenince") || strings.Contains(d, "Gizli") {
		t.Fatal(d)
	}
	long := strings.Repeat("a", 200)
	for range 7 {
		call(t, x.h, "POST", "/api/v1/skills", `{"name":"b","description":"`+long+`","steps":"x","auto":true}`, 200)
	}
	call(t, x.h, "POST", "/api/v1/skills", `{"name":"b","description":"`+long+`","steps":"x","auto":true}`, 409)
	call(t, x.h, "POST", "/api/v1/skills", `{"name":"b","description":"`+long+`","steps":"x"}`, 200)
	if offered() == "" {
		t.Fatal("araçlar bağlama sığmadı")
	}
}

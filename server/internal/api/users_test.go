package api

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/engine"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/store"
)

type house struct {
	*testing.T
	h http.Handler
	o Options

	dir string
}

func newHouse(t *testing.T, e engine.Engine) *house {
	t.Helper()
	o, dir := fullOptions(t, e, 0)
	if err := o.Access.SetRemoteHost(context.Background(), remoteName); err != nil {
		t.Fatal(err)
	}
	return &house{t, New(o), o, dir}
}

// join kişi ekler ve eşleşmiş cihazını döner.
func (x *house) join(settings string) (id, cookie string) {
	x.Helper()
	list := call(x.T, x.h, "POST", "/api/v1/users", settings, 200)["users"].([]any)
	id = list[len(list)-1].(map[string]any)["id"].(string)
	code := call(x.T, x.h, "POST", "/api/v1/pairing", `{"userId":"`+id+`"}`, 200)["code"].(string)
	w := do(x.h, "POST", "/api/v1/pairing/claim", `{"code":"`+code+`","name":"Telefon"}`, fromRemote(""))
	cookie, _, _ = strings.Cut(w.Header().Get("Set-Cookie"), ";")
	return id, cookie
}

func (x *house) as(cookie, method, path, body string, want int) map[string]any {
	x.Helper()
	w := do(x.h, method, path, body, fromRemote(cookie))
	if w.Code != want {
		x.Fatalf("%s %s: kod=%d, beklenen=%d: %s", method, path, w.Code, want, w.Body)
	}
	var out map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return out
}

func idIn(m map[string]any, key string) string { return m[key].(map[string]any)["id"].(string) }

// send soruyu sorar ve cevabın bitmesini bekler.
func (x *house) send(cookie, chat, text string) {
	x.Helper()
	x.as(cookie, "POST", "/api/v1/chats/"+chat+"/messages", `{"content":"`+text+`","model":"m"}`, 202)
	x.idle()
}

func (x *house) idle() {
	for x.o.Runs.Active() || x.o.Jobs.Active() {
		time.Sleep(2 * time.Millisecond)
	}
}

const secretWord = "TURKUAZ"

// fill kişinin her türden bir kaydını oluşturur ve kimliklerini döner.
func (x *house) fill(user, cookie string) map[string]string {
	x.Helper()
	ids := map[string]string{}
	ids["folder"] = idIn(x.as(cookie, "POST", "/api/v1/folders", `{"name":"TURKUAZ klasör"}`, 200), "folder")
	ids["collection"] = idIn(x.as(cookie, "POST", "/api/v1/collections", `{"name":"TURKUAZ havuz"}`, 200), "collection")
	ids["project"] = idIn(x.as(cookie, "POST", "/api/v1/projects", `{"name":"TURKUAZ proje","instructions":"TURKUAZ"}`, 200), "project")
	ids["file"] = idIn(x.as(cookie, "POST", "/api/v1/files", `{"name":"a.txt","data":"`+base64.StdEncoding.EncodeToString([]byte("TURKUAZ dosya"))+`"}`, 200), "file")
	ids["image"] = idIn(x.as(cookie, "POST", "/api/v1/images", `{"data":"`+pngBase64(x.T, 8, 8)+`"}`, 200), "image")
	ids["chat"] = idIn(x.as(cookie, "POST", "/api/v1/chats", `{"model":"m"}`, 201), "chat")
	x.as(cookie, "POST", "/api/v1/instructions", `{"text":"TURKUAZ talimat"}`, 200)
	x.as(cookie, "POST", "/api/v1/memories", `{"text":"TURKUAZ hatıra"}`, 200)
	x.as(cookie, "POST", "/api/v1/assistants", `{"name":"TURKUAZ","instructions":"TURKUAZ","model":""}`, 200)
	x.as(cookie, "POST", "/api/v1/prompts", `{"title":"TURKUAZ","content":"TURKUAZ"}`, 200)
	x.as(cookie, "POST", "/api/v1/skills", `{"name":"TURKUAZ","description":"TURKUAZ","steps":"TURKUAZ"}`, 200)
	for key, path := range map[string]string{"memory": "memories", "assistant": "assistants", "prompt": "prompts", "skill": "skills"} {
		ids[key] = x.as(cookie, "GET", "/api/v1/"+path, "", 200)[path].([]any)[0].(map[string]any)["id"].(string)
	}
	turn := x.as(cookie, "POST", "/api/v1/chats/"+ids["chat"]+"/messages", `{"content":"TURKUAZ soru","model":"m","files":["`+ids["file"]+`"]}`, 202)
	x.idle()
	ids["run"], ids["message"] = turn["runId"].(string), turn["assistant"].(map[string]any)["id"].(string)
	ids["artifact"] = idIn(x.as(cookie, "POST", "/api/v1/artifacts", `{"chatId":"`+ids["chat"]+`","title":"TURKUAZ","language":"markdown","content":"TURKUAZ"}`, 200), "artifact")
	ids["schedule"] = idIn(x.as(cookie, "POST", "/api/v1/schedules", `{"kind":"weekly","goal":"TURKUAZ","model":"m","minute":480,"weekdays":1,"minutes":5,"calls":5}`, 200), "schedule")
	x.as(cookie, "POST", "/api/v1/jobs", `{"goal":"TURKUAZ görev","model":"m","minutes":5,"calls":5}`, 200)
	x.idle()
	ids["job"] = x.as(cookie, "GET", "/api/v1/jobs", "", 200)["jobs"].([]any)[0].(map[string]any)["id"].(string)

	ctx := context.Background()
	c, err := x.o.Store.AddToolCall(ctx, user, ids["message"], store.ToolCall{Name: "calculate", Arguments: json.RawMessage(`{"expression":"TURKUAZ"}`), Status: "done"})
	if err != nil {
		x.Fatal(err)
	}
	ids["call"] = c.ID
	files := []store.CallFile{{Name: "TURKUAZ.txt", Mime: "text/plain", Data: []byte("TURKUAZ")}}
	if err := x.o.Store.AddCallFiles(ctx, c.ID, files); err != nil {
		x.Fatal(err)
	}
	p, err := x.o.Store.AddPicture(ctx, user, store.Picture{Status: store.StatusQueued, Prompt: "TURKUAZ", Model: "g", Kind: "create"})
	if err != nil {
		x.Fatal(err)
	}
	ids["picture"] = p.ID
	if err := x.o.Store.AddNotification(ctx, user, ids["chat"], "TURKUAZ", store.StatusComplete, "m"); err != nil {
		x.Fatal(err)
	}
	conn, err := x.o.Store.SaveConnection(ctx, user, store.Connection{Name: "TURKUAZ", Slug: "turkuaz"})
	if err != nil {
		x.Fatal(err)
	}
	ids["connection"] = conn.ID
	x.as(cookie, "POST", "/api/v1/chats/"+ids["chat"]+"/share", `{"days":1}`, 200)
	ids["share"] = x.as(cookie, "GET", "/api/v1/shares", "", 200)["shares"].([]any)[0].(map[string]any)["id"].(string)
	return ids
}

// view kişinin gördüğü her şeyin metnidir.
func (x *house) view(cookie string, ids map[string]string) string {
	var b strings.Builder
	for _, r := range (&server{x.o}).routes() {
		method, path, _ := strings.Cut(r.pattern, " ")
		if method != "GET" || r.level > member || strings.Contains(path, "/events") || strings.Contains(path, "{token}") || strings.HasSuffix(path, "/session") {
			continue
		}
		if strings.Contains(path, "{") {
			path = strings.NewReplacer("/chats/{id}", "/chats/"+ids["chat"], "/collections/{id}", "/collections/"+ids["collection"], "/artifacts/{id}", "/artifacts/"+ids["artifact"], "{n}", "1", "/files/{id}", "/files/"+ids["file"]).Replace(path)
			if strings.Contains(path, "{") {
				continue
			}
		}
		w := do(x.h, "GET", path+"?q=TURKUAZ&after=0&n=0", "", fromRemote(cookie))
		fmt.Fprintf(&b, "%s %d %s\n", path, w.Code, w.Body)
	}
	return b.String()
}

func TestNobodyReachesAnotherUsersData(t *testing.T) {
	x := newHouse(t, echoEngine{})
	ayse, a := x.join(`{"name":"Ayşe","role":"member"}`)
	_, b := x.join(`{"name":"Baran","role":"member"}`)
	ids := x.fill(ayse, a)
	before := x.view(a, ids)
	for _, word := range []string{"TURKUAZ klasör", "TURKUAZ havuz", "TURKUAZ proje", "TURKUAZ dosya", "TURKUAZ soru", "TURKUAZ talimat", "TURKUAZ hatıra", "TURKUAZ görev"} {
		if !strings.Contains(before, word) {
			t.Fatalf("Ayşe kendi verisini görmüyor: %s", word)
		}
	}

	hidden := regexp.MustCompile(secretWord + "|" + strings.Join(values(ids), "|"))
	// Gövde her ucun anlayacağı alanları ve Ayşe'nin kimliklerini taşır.
	body, _ := json.Marshal(map[string]any{
		"content": "x", "model": "m", "name": "n", "title": "t", "text": "x", "goal": "g", "instructions": "i", "request": "r", "language": "markdown", "decision": "once", "action": "cancel",
		"minutes": 5, "calls": 5, "days": 1, "base": 1, "kind": "weekly", "weekdays": 1, "minute": 1, "enabled": false, "pinned": true, "data": "eA==", "messageId": ids["message"], "message": ids["message"],
		"images": []string{ids["image"]}, "files": []string{ids["file"]}, "chatId": ids["chat"], "folderId": ids["folder"], "collectionId": ids["collection"], "projectId": ids["project"], "assistantId": ids["assistant"], "sourceId": ids["image"], "imageId": ids["image"], "editOf": ids["message"],
	})
	param := regexp.MustCompile(`\{\w+\}`)
	tried := 0
	for _, who := range []struct{ name, cookie string }{{"Baran", b}, {"sahip", ""}} {
		for _, r := range (&server{x.o}).routes() {
			method, pattern, _ := strings.Cut(r.pattern, " ")
			if strings.HasSuffix(pattern, "/events") || strings.Contains(pattern, "/users") || strings.Contains(pattern, "/pairing") || strings.Contains(pattern, "/remote") || strings.Contains(pattern, "/devices") || strings.Contains(pattern, "/backups") || r.level == owner || strings.HasSuffix(pattern, "-env") || pattern == "/api/v1/apps" {
				continue
			}
			paths := []string{pattern}
			if strings.Contains(pattern, "{") {
				paths = nil
				for _, id := range ids {
					p := param.ReplaceAllString(strings.Replace(strings.Replace(pattern, "{message}", ids["message"], 1), "{call}", ids["call"], 1), id)
					if strings.Contains(pattern, "{n}") {
						p = strings.Replace(strings.Replace(pattern, "{id}", id, 1), "{n}", "1", 1)
					}
					paths = append(paths, p)
				}
			}
			for _, path := range paths {
				tried++
				send := ""
				if method != "GET" {
					send = string(body)
				}
				edit := fromRemote(who.cookie)
				if who.cookie == "" {
					edit = nil
				}
				w := do(x.h, method, path+"?q=TURKUAZ&after=0&n=0", send, edit)
				if found := hidden.FindString(w.Body.String()); found != "" {
					t.Errorf("%s: %s %s Ayşe'nin verisini verdi (%s)", who.name, method, path, found)
				}
				if strings.Contains(pattern, "{") && w.Code < 400 {
					t.Errorf("%s: %s %s kabul edildi: %d %s", who.name, method, path, w.Code, w.Body)
				}
				if w.Code >= 500 && w.Code != 503 {
					t.Errorf("%s: %s %s: %d %s", who.name, method, path, w.Code, w.Body)
				}
			}
		}
	}
	x.idle()
	if after := x.view(a, ids); after != before {
		t.Errorf("Ayşe'nin verisi değişti:\n%s\n---\n%s", before, after)
	}
	if tried < 500 {
		t.Fatalf("yalnızca %d istek denendi", tried)
	}
}

// leftovers veritabanının bütün metin alanlarında verilen sözleri arar.
func (x *house) leftovers(words ...string) string {
	x.Helper()
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(filepath.Join(x.dir, "hub.db"))+"?mode=ro")
	if err != nil {
		x.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	column := func(q string) (out []string) {
		rows, err := db.Query(q)
		if err != nil {
			x.Fatal(q, err)
		}
		defer rows.Close()
		for rows.Next() {
			var v string
			if err := rows.Scan(&v); err != nil {
				x.Fatal(q, err)
			}
			out = append(out, v)
		}
		return out
	}
	for _, t := range column(`SELECT name FROM sqlite_schema WHERE type = 'table' AND name NOT LIKE 'search_%' AND name NOT LIKE 'part_search%'`) {
		for _, c := range column(`SELECT name FROM pragma_table_info('` + t + `')`) {
			for _, w := range words {
				if n := column(`SELECT count(*) FROM "` + t + `" WHERE instr(CAST("` + c + `" AS TEXT), '` + w + `')`); n[0] != "0" {
					return t + "." + c + ": " + w
				}
			}
		}
	}
	return ""
}

func values(m map[string]string) (out []string) {
	for _, v := range m {
		out = append(out, v)
	}
	return out
}

func TestEveryRouteHasALevel(t *testing.T) {
	x := newHouse(t, echoEngine{})
	_, g := x.join(`{"name":"Misafir","role":"guest","days":1}`)
	_, m := x.join(`{"name":"Üye","role":"member"}`)
	for _, r := range (&server{x.o}).routes() {
		if r.level < open || r.level > local {
			t.Errorf("%s düzeysiz", r.pattern)
		}
		method, path, _ := strings.Cut(r.pattern, " ")
		if strings.HasSuffix(path, "/events") {
			continue
		}
		body := ""
		if method != "GET" {
			body = `{}`
		}
		for name, c := range map[string]struct {
			cookie string
			level  level
		}{"eşleşmemiş": {"", open}, "misafir": {g, guest}, "üye": {m, member}} {
			w := do(x.h, method, strings.NewReplacer("{", "", "}", "").Replace(path), body, fromRemote(c.cookie))
			var out map[string]any
			_ = json.Unmarshal(w.Body.Bytes(), &out)
			code := ""
			if w.Code >= 400 {
				code, _ = errorCode(out).(string)
			}
			closed := slices.Contains([]string{"unpaired", "local_only", "not_allowed"}, code)
			if closed != (r.level > c.level) {
				t.Errorf("%s: %s kod=%s", name, r.pattern, code)
			}
		}
	}
	if w := do(x.h, "POST", "/api/v1/x", `{}`, func(r *http.Request) { r.Host = "evil" }); w.Code != 403 {
		t.Fatal(w.Code)
	}
	forgotten := guard(x.o.Access, x.o.Store, nil, allow(0, func(http.ResponseWriter, *http.Request) { t.Error("düzeysiz uç açıldı") }))
	do(forgotten, "GET", "/api/v1/x", "", fromRemote(m))
	do(forgotten, "GET", "/api/v1/x", "", nil)
}

type twoModels struct{ echoEngine }

func (twoModels) Models(context.Context) ([]engine.Model, error) {
	return []engine.Model{{Name: "m"}, {Name: "büyük", Vision: true}}, nil
}

func TestLimitsOfAPerson(t *testing.T) {
	x := newHouse(t, twoModels{})
	id, c := x.join(`{"name":"Can","role":"member","models":["m"],"dailyLimit":2}`)
	if got := x.as(c, "GET", "/api/v1/models", "", 200)["models"].([]any); len(got) != 1 {
		t.Fatal(got)
	}
	chat := idIn(x.as(c, "POST", "/api/v1/chats", `{"model":"m"}`, 201), "chat")
	path := "/api/v1/chats/" + chat + "/messages"
	if got := errorCode(x.as(c, "POST", path, `{"content":"x","model":"büyük"}`, 403)); got != "model_not_allowed" {
		t.Fatal(got)
	}
	img := idIn(x.as(c, "POST", "/api/v1/images", `{"data":"`+pngBase64(t, 8, 8)+`"}`, 200), "image")
	x.as(c, "POST", path, `{"content":"x","model":"m","images":["`+img+`"]}`, 400) // gören model ona kapalı
	x.send(c, chat, "bir")
	x.send(c, chat, "iki")
	// Sohbeti silmek sınırı sıfırlamaz; görev de aynı sınıra takılır.
	x.as(c, "DELETE", "/api/v1/chats/"+chat, `{}`, 200)
	x.as(c, "DELETE", "/api/v1/trash/"+chat, `{}`, 200)
	chat = idIn(x.as(c, "POST", "/api/v1/chats", `{"model":"m"}`, 201), "chat")
	if got := errorCode(x.as(c, "POST", "/api/v1/chats/"+chat+"/messages", `{"content":"x","model":"m"}`, 429)); got != "daily_limit" {
		t.Fatal(got)
	}
	x.as(c, "POST", "/api/v1/pictures", `{"prompt":"x"}`, 429)
	if used := x.as(c, "GET", "/api/v1/session", "", 200)["user"].(map[string]any)["usedToday"]; used != 2.0 {
		t.Fatal(used)
	}
	call(t, x.h, "POST", "/api/v1/users", `{"id":"`+id+`","name":"Can","role":"member","dailyLimit":0}`, 200)
	x.send(c, chat, "üç")
	// Sahip kısıtlanamaz, silinemez; kimse sahip yapılamaz.
	call(t, x.h, "POST", "/api/v1/users", `{"id":"local","name":"x","role":"guest","days":1}`, 404)
	call(t, x.h, "DELETE", "/api/v1/users/local", `{}`, 404)
	call(t, x.h, "POST", "/api/v1/users", `{"name":"x","role":"owner"}`, 400)
	call(t, x.h, "POST", "/api/v1/users", `{"name":"x","role":"guest"}`, 400) // misafirin süresi olmalı
}

// Sahip kişileri telefonundan da yönetir; kalıcı silme ve eşleme bilgisayarda kalır (ADR-0047).
func TestOwnerManagesPeopleFromPhone(t *testing.T) {
	x := newHouse(t, echoEngine{})
	code := call(t, x.h, "POST", "/api/v1/pairing", `{}`, 200)["code"].(string)
	w := do(x.h, "POST", "/api/v1/pairing/claim", `{"code":"`+code+`","name":"Telefon"}`, fromRemote(""))
	mine, _, _ := strings.Cut(w.Header().Get("Set-Cookie"), ";")
	list := x.as(mine, "POST", "/api/v1/users", `{"name":"Can","role":"member"}`, 200)["users"].([]any)
	id := list[len(list)-1].(map[string]any)["id"].(string)
	x.as(mine, "GET", "/api/v1/users", "", 200)
	x.as(mine, "POST", "/api/v1/users/"+id+"/close", `{}`, 200)
	x.as(mine, "DELETE", "/api/v1/users/"+id, `{}`, 403)
	x.as(mine, "POST", "/api/v1/pairing", `{}`, 403)
	_, member := x.join(`{"name":"Üye","role":"member"}`)
	x.as(member, "GET", "/api/v1/users", "", 403)
	x.as(member, "POST", "/api/v1/users", `{"name":"x","role":"member"}`, 403)
	x.as(member, "POST", "/api/v1/users/"+id+"/close", `{}`, 403)
}

func TestGuestLeavesWhenTimeIsUp(t *testing.T) {
	x := newHouse(t, echoEngine{})
	id, c := x.join(`{"name":"Misafir","role":"guest","days":1}`)
	chat := idIn(x.as(c, "POST", "/api/v1/chats", `{"model":"m"}`, 201), "chat")
	x.as(c, "POST", "/api/v1/chats/"+chat+"/messages", `{"content":"x","model":"m","tools":true}`, 403)
	x.as(c, "POST", "/api/v1/chats/"+chat+"/messages", `{"content":"x","model":"m","web":true}`, 403)
	x.send(c, chat, "merhaba")

	u, err := x.o.Store.User(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	// Süre dolunca açık bağlantı da kapanır.
	u.ExpiresAt = time.Now().Add(150 * time.Millisecond).UnixMilli()
	if _, err := x.o.Store.SaveUser(context.Background(), u); err != nil {
		t.Fatal(err)
	}
	closed := make(chan struct{})
	go func() { do(x.h, "GET", "/api/v1/events", "", fromRemote(c)); close(closed) }()
	select {
	case <-closed:
	case <-time.After(5 * time.Second):
		t.Fatal("akış açık kaldı")
	}
	if got := errorCode(x.as(c, "GET", "/api/v1/chats", "", 403)); got != "access_expired" {
		t.Fatal(got)
	}
	if s := x.as(c, "GET", "/api/v1/session", "", 200); s["expired"] != true {
		t.Fatal(s)
	}
	call(t, x.h, "POST", "/api/v1/pairing", `{"userId":"`+id+`"}`, 403)
}

func TestClosingAndDeletingAPerson(t *testing.T) {
	x := newHouse(t, echoEngine{})
	id, a := x.join(`{"name":"Ayşe","role":"member"}`)
	_, b := x.join(`{"name":"Baran","role":"member"}`)
	ids := x.fill(id, a)
	chat := idIn(x.as(b, "POST", "/api/v1/chats", `{"model":"m"}`, 201), "chat")
	x.send(b, chat, "benimki")
	x.as(b, "POST", "/api/v1/instructions", `{"text":"Baran'ın"}`, 200)

	call(t, x.h, "POST", "/api/v1/users/"+id+"/close", `{}`, 200)
	x.as(a, "GET", "/api/v1/chats", "", 401)
	list := call(t, x.h, "DELETE", "/api/v1/users/"+id, `{}`, 200)["users"].([]any)
	if len(list) != 2 {
		t.Fatal(list)
	}
	if left := x.leftovers(append(values(ids), secretWord, id)...); left != "" {
		t.Fatal(left)
	}
	if got := x.as(b, "GET", "/api/v1/chats/"+chat, "", 200)["messages"].([]any); len(got) != 2 {
		t.Fatal(got)
	}
	if got := x.as(b, "GET", "/api/v1/instructions", "", 200)["text"]; got != "Baran'ın" {
		t.Fatal(got)
	}
}

func TestSharedChatIsAFrozenReadOnlyCopy(t *testing.T) {
	x := newHouse(t, echoEngine{})
	_, a := x.join(`{"name":"Ayşe","role":"member"}`)
	_, b := x.join(`{"name":"Baran","role":"member"}`)
	chat := idIn(x.as(a, "POST", "/api/v1/chats", `{"model":"m"}`, 201), "chat")
	x.send(a, chat, "paylaşılan")
	x.as(b, "POST", "/api/v1/chats/"+chat+"/share", `{"days":1}`, 404)
	x.as(a, "POST", "/api/v1/chats/"+chat+"/share", `{"days":0}`, 400)
	made := x.as(a, "POST", "/api/v1/chats/"+chat+"/share", `{"days":1}`, 200)
	if made["url"] != "https://"+remoteName+made["path"].(string) {
		t.Fatal(made)
	}
	x.send(a, chat, "sonradan")

	path := "/api/v1" + made["path"].(string)
	got := x.as("", "GET", path, "", 200) // eşleşmemiş cihaz
	if raw, _ := json.Marshal(got); len(got["messages"].([]any)) != 2 || strings.Contains(string(raw), "sonradan") || strings.Contains(string(raw), chat) {
		t.Fatal(got)
	}
	x.as("", "GET", path+"x", "", 404)
	x.as("", "GET", "/api/v1/chats/"+chat, "", 401)
	x.as(a, "DELETE", "/api/v1/chats/"+chat, `{}`, 200) // çöpteki sohbet görünmez
	x.as("", "GET", path, "", 404)
	x.as(a, "POST", "/api/v1/trash/"+chat+"/restore", `{}`, 200)
	share := x.as(a, "GET", "/api/v1/shares", "", 200)["shares"].([]any)[0].(map[string]any)["id"].(string)
	x.as(b, "DELETE", "/api/v1/shares/"+share, `{}`, 404)
	x.as(a, "DELETE", "/api/v1/shares/"+share, `{}`, 200)
	x.as("", "GET", path, "", 404)
}

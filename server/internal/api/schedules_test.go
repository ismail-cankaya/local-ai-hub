package api

import "testing"

func TestScheduleEndpoints(t *testing.T) {
	h := chatServer(t, echoEngine{})
	const good = `{"kind":"weekly","goal":"Özet","model":"m","minute":480,"weekdays":62,"minutes":5,"calls":5}`
	call(t, h, "POST", "/api/v1/schedules", `{"kind":"weekly","goal":"Özet","model":"m","minute":480,"weekdays":0,"minutes":5,"calls":5}`, 400)
	call(t, h, "POST", "/api/v1/schedules", `{"kind":"folder","goal":"Özet","model":"m","folder":"yok","minutes":5,"calls":5}`, 400)
	x := call(t, h, "POST", "/api/v1/schedules", good, 200)["schedule"].(map[string]any)
	path := "/api/v1/schedules/" + x["id"].(string)
	call(t, h, "PATCH", path, `{"enabled":false}`, 200)
	list := call(t, h, "GET", "/api/v1/schedules", "", 200)["schedules"].([]any)
	if len(list) != 1 || list[0].(map[string]any)["enabled"] != false {
		t.Fatal(list)
	}
	call(t, h, "PUT", path, `{"kind":"weekly","goal":"Haber","model":"m","minute":480,"weekdays":0,"minutes":5,"calls":5}`, 400)
	edited := call(t, h, "PUT", path, `{"kind":"weekly","goal":"Haber","model":"m","minute":490,"weekdays":1,"minutes":6,"calls":7}`, 200)["schedule"].(map[string]any)
	if edited["goal"] != "Haber" || edited["enabled"] != false || edited["id"] != x["id"] {
		t.Fatal(edited)
	}
	call(t, h, "DELETE", path, `{}`, 200)
	call(t, h, "PATCH", path, `{"enabled":true}`, 404)
	call(t, h, "PUT", path, good, 404)
}

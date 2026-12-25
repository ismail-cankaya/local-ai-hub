package api

import "testing"

func TestWebSearchSettings(t *testing.T) {
	h := chatServer(t, echoEngine{})
	if got := call(t, h, "GET", "/api/v1/web-search", ``, 200); got["ready"] != false {
		t.Fatalf("%v", got)
	}
	got := call(t, h, "POST", "/api/v1/web-search", `{"provider":"tavily","key":"tvly-gizli"}`, 200)
	if got["ready"] != true || got["hasKey"] != true || got["key"] != nil {
		t.Fatalf("%v", got)
	}
	if c := errorCode(call(t, h, "POST", "/api/v1/web-search", `{"provider":"searxng","url":"x"}`, 400)); c != "web_search_address" {
		t.Fatalf("%v", c)
	}
}

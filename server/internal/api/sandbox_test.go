package api

import (
	"net/http"
	"strings"
	"testing"
)

func TestSandboxFrameIsClosed(t *testing.T) {
	h := chatServer(t, echoEngine{})
	if w := do(h, "GET", "/api/v1/sandbox/frame", "", nil); w.Code != 403 {
		t.Fatal("çerçeve dışında açıldı", w.Code)
	}
	w := do(h, "GET", "/api/v1/sandbox/frame", "", func(r *http.Request) { r.Header.Set("Sec-Fetch-Dest", "iframe") })
	csp := w.Header().Get("Content-Security-Policy")
	for _, want := range []string{"sandbox allow-scripts;", "default-src 'none'", "connect-src 'none'"} {
		if w.Code != 200 || !strings.Contains(csp, want) {
			t.Fatal(w.Code, csp)
		}
	}
	if strings.Contains(csp, "allow-same-origin") || strings.Contains(csp, "http") {
		t.Fatal(csp)
	}
}

func TestSandboxEndpointsRejectUnknown(t *testing.T) {
	h := chatServer(t, echoEngine{})
	call(t, h, "POST", "/api/v1/sandbox/jobs/yok/claim", `{}`, 409)
	call(t, h, "POST", "/api/v1/sandbox/jobs/yok/result", `{"output":"x"}`, 409)
	call(t, h, "GET", "/api/v1/sandbox/packages/hub.db", "", 404)
	call(t, h, "GET", "/api/v1/call-files/yok", "", 404)
}

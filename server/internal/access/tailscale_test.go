package access

import "testing"

func TestParseTailscaleStatus(t *testing.T) {
	status := `{"BackendState":"Running","Self":{"DNSName":"PC.tail1.ts.net."},"CertDomains":["pc.tail1.ts.net"]}`
	serve := `{"TCP":{"443":{"HTTPS":true}},"Web":{"pc.tail1.ts.net:443":{"Handlers":{"/":{"Proxy":"http://127.0.0.1:7410"}}}}}`
	got := parseTailscale([]byte(status), []byte(serve), "7410")
	want := Tailscale{Installed: true, Running: true, Host: "pc.tail1.ts.net", HTTPS: true, Serving: true}
	if got != want {
		t.Fatalf("%+v", got)
	}
	if parseTailscale([]byte(status), []byte(serve), "9999").Serving {
		t.Error("başka kapıya giden Serve bizim sayıldı")
	}
	if parseTailscale([]byte(status), []byte(`{}`), "7410").Serving {
		t.Error("boş Serve ayarı açık sayıldı")
	}
	funnel := `{"Web":{"pc.tail1.ts.net:443":{"Handlers":{"/":{"Proxy":"http://127.0.0.1:7410"}}}},"AllowFunnel":{"pc.tail1.ts.net:443":true}}`
	if !parseTailscale([]byte(status), []byte(funnel), "7410").Funnel {
		t.Error("herkese açık paylaşım fark edilmedi")
	}
	if got := parseTailscale([]byte(`{"BackendState":"Stopped"}`), nil, "7410"); got.Running || !got.Installed {
		t.Errorf("%+v", got)
	}
}

package access

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"strings"
	"syscall"
	"time"
)

// Tailscale bilgisayardaki kurulumun salt okunur özetidir. Servis Tailscale ayarını hiçbir zaman değiştirmez.
type Tailscale struct {
	Installed bool   `json:"installed"`
	Running   bool   `json:"running"`
	Host      string `json:"host"`
	HTTPS     bool   `json:"https"`   // ağda HTTPS sertifikası açık
	Serving   bool   `json:"serving"` // Serve bu servise yönleniyor
	Funnel    bool   `json:"funnel"`  // herkese açık paylaşım açık: istenmez
}

func ReadTailscale(ctx context.Context, port string) Tailscale {
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	read := func(args ...string) ([]byte, error) {
		cmd := exec.CommandContext(ctx, "tailscale", args...)
		cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
		return cmd.Output()
	}
	status, err := read("status", "--json", "--peers=false")
	if errors.Is(err, exec.ErrNotFound) {
		return Tailscale{}
	}
	serve, _ := read("serve", "status", "--json")
	return parseTailscale(status, serve, port)
}

func parseTailscale(status, serve []byte, port string) Tailscale {
	t := Tailscale{Installed: true}
	var st struct {
		BackendState string
		Self         struct{ DNSName string }
		CertDomains  []string
	}
	_ = json.Unmarshal(status, &st)
	t.Running = st.BackendState == "Running"
	t.Host = strings.ToLower(strings.TrimSuffix(st.Self.DNSName, "."))
	t.HTTPS = len(st.CertDomains) > 0

	var sv struct {
		Web map[string]struct {
			Handlers map[string]struct{ Proxy string }
		}
		AllowFunnel map[string]bool
	}
	_ = json.Unmarshal(serve, &sv)
	for site, web := range sv.Web {
		proxy := web.Handlers["/"].Proxy
		if strings.HasPrefix(site, t.Host+":") && (strings.HasSuffix(proxy, "127.0.0.1:"+port) || strings.HasSuffix(proxy, "localhost:"+port)) {
			t.Serving = true
			t.Funnel = sv.AllowFunnel[site]
		}
	}
	return t
}

// TestRemote servise dışarıdan gelen bir cihaz gibi bağlanır; sertifikayı da böylece dener.
func (a *Access) TestRemote(ctx context.Context) error {
	host := a.RemoteHost()
	if host == "" {
		return ErrBadHost
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	r, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://"+host+"/api/v1/session", nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(r)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(body), `"paired":false`) {
		return fmt.Errorf("beklenmeyen cevap: %d", resp.StatusCode)
	}
	return nil
}

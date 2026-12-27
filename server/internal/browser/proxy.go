package browser

import (
	"context"
	"io"
	"net"
	"net/http"
	"time"
)

// Dial verilen adrese bağlanır; servis yalnızca herkese açık adreslere bağlananı verir.
type Dial func(ctx context.Context, network, address string) (net.Conn, error)

// proxy tarayıcının bütün trafiğini tek ve denetimli bir çıkıştan geçirir.
type proxy struct {
	dial   Dial
	plain  *http.Transport
	server *http.Server
	addr   string
}

func newProxy(dial Dial) (*proxy, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	p := &proxy{dial: dial, addr: ln.Addr().String(), plain: &http.Transport{DialContext: dial, DisableCompression: true, IdleConnTimeout: 30 * time.Second}}
	p.server = &http.Server{Handler: p, ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = p.server.Serve(ln) }()
	return p, nil
}

func (p *proxy) close() {
	_ = p.server.Close()
	p.plain.CloseIdleConnections()
}

func (p *proxy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodConnect {
		p.forward(w, r)
		return
	}
	target, err := p.dial(r.Context(), "tcp", r.Host)
	if err != nil {
		http.Error(w, "Bu adrese bağlanılmadı.", http.StatusForbidden)
		return
	}
	defer target.Close()
	client, buffered, err := http.NewResponseController(w).Hijack()
	if err != nil {
		return
	}
	defer client.Close()
	if _, err := io.WriteString(client, "HTTP/1.1 200 OK\r\n\r\n"); err != nil {
		return
	}
	done := make(chan struct{}, 2)
	go func() { _, _ = io.Copy(target, buffered); done <- struct{}{} }()
	go func() { _, _ = io.Copy(client, target); done <- struct{}{} }()
	<-done
}

func (p *proxy) forward(w http.ResponseWriter, r *http.Request) {
	if r.URL.Scheme != "http" || r.URL.Host == "" {
		http.Error(w, "geçersiz istek", http.StatusBadRequest)
		return
	}
	out := r.Clone(r.Context())
	out.RequestURI = ""
	for _, h := range []string{"Proxy-Connection", "Proxy-Authorization", "Connection", "Upgrade"} {
		out.Header.Del(h)
	}
	resp, err := p.plain.RoundTrip(out)
	if err != nil {
		http.Error(w, "Bu adrese bağlanılmadı.", http.StatusForbidden)
		return
	}
	defer resp.Body.Close()
	for k, v := range resp.Header {
		w.Header()[k] = v
	}
	w.Header().Del("Connection")
	w.WriteHeader(resp.StatusCode)
	_, _ = io.Copy(w, resp.Body)
}

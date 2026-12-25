package api

import (
	"context"
	"errors"
	"log/slog"
	"mime"
	"net"
	"net/http"
	"strings"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/access"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/store"
)

const (
	csp        = "default-src 'self'; img-src 'self' data: blob:; object-src 'none'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'"
	cookieName = "hub_device"
)

// caller isteği yapanı anlatır: bilgisayarın kendisi ya da (eşleşmişse) uzak bir cihaz.
type caller struct {
	local  bool
	device *store.Device
}

type callerKey struct{}

func callerOf(r *http.Request) caller {
	c, _ := r.Context().Value(callerKey{}).(caller)
	return c
}

// guard her isteğin nereden geldiğini belirler ve izinsiz olanı durdurur (ADR-0006, ADR-0010).
func guard(a *access.Access, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", csp)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")

		var c caller
		var origin string
		switch {
		case localHost(r.Host) && !forwarded(r):
			c.local, origin = true, "http://"+r.Host
		case a != nil && a.RemoteHost() != "" && r.Host == a.RemoteHost() && r.Header.Get("Tailscale-Funnel-Request") == "":
			origin = "https://" + r.Host
		default:
			writeError(w, http.StatusForbidden, "forbidden_host")
			return
		}
		if !strings.HasPrefix(r.URL.Path, "/api/") {
			next.ServeHTTP(w, r)
			return
		}
		if o := r.Header.Get("Origin"); o != "" && o != origin {
			writeError(w, http.StatusForbidden, "forbidden_origin")
			return
		}
		if site := r.Header.Get("Sec-Fetch-Site"); site == "cross-site" || site == "same-site" {
			writeError(w, http.StatusForbidden, "forbidden_origin")
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			// Tarayıcı bu iki türü başka siteden izinsiz gönderemez.
			mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
			if mt != "application/json" && !(mt == "audio/wav" && strings.HasPrefix(r.URL.Path, "/api/v1/speech/")) {
				writeError(w, http.StatusUnsupportedMediaType, "json_required")
				return
			}
		}
		ctx := r.Context()
		if !c.local {
			var token string
			if cookie, err := r.Cookie(cookieName); err == nil {
				token = cookie.Value
			}
			d, err := a.Authenticate(ctx, token)
			switch {
			case err == nil:
				c.device = &d
				var release func()
				ctx, release = a.Bind(ctx, d.ID)
				defer release()
			case !errors.Is(err, access.ErrUnauthorized):
				slog.Error("cihaz denetlenemedi", "hata", err)
				writeError(w, http.StatusInternalServerError, "internal")
				return
			case r.URL.Path != "/api/v1/session" && r.URL.Path != "/api/v1/pairing/claim":
				writeError(w, http.StatusUnauthorized, "unpaired")
				return
			}
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(ctx, callerKey{}, c)))
	})
}

// localOnly ucu yalnızca bilgisayarın kendisine açar.
func localOnly(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !callerOf(r).local {
			writeError(w, http.StatusForbidden, "local_only")
			return
		}
		next(w, r)
	}
}

// forwarded isteği bir vekilin ilettiğini gösterir; Tailscale Serve bu başlıkları her zaman ekler.
func forwarded(r *http.Request) bool {
	for name := range r.Header {
		if name == "Forwarded" || strings.HasPrefix(name, "X-Forwarded-") || strings.HasPrefix(name, "Tailscale-") {
			return true
		}
	}
	return false
}

func localHost(hostport string) bool {
	host, _, err := net.SplitHostPort(hostport)
	if err != nil {
		host = hostport
	}
	return host == "127.0.0.1" || host == "localhost"
}

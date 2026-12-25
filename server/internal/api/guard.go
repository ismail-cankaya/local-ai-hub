package api

import (
	"context"
	"errors"
	"log/slog"
	"mime"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/access"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/apps"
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
	user   store.User // eşleşmemişse boş
}

type callerKey struct{}

func callerOf(r *http.Request) caller {
	c, _ := r.Context().Value(callerKey{}).(caller)
	return c
}

func userOf(r *http.Request) store.User { return callerOf(r).user }

// guard her isteğin nereden geldiğini belirler ve izinsiz olanı durdurur (ADR-0006, ADR-0010).
func guard(a *access.Access, st *store.Store, open, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if open != nil && apps.Mine(r.URL.Path) {
			// Uygulamaları adres değil anahtar tanıtır (ADR-0036); uzaktan erişim kapalıysa dışarıdan yine gelinmez.
			if forwarded(r) && !remote(a, r) {
				writeError(w, http.StatusForbidden, "forbidden_host")
				return
			}
			open.ServeHTTP(w, r)
			return
		}
		h := w.Header()
		h.Set("Content-Security-Policy", csp)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")

		var c caller
		var origin string
		switch {
		case localHost(r.Host) && !forwarded(r):
			c.local, origin = true, "http://"+r.Host
		case remote(a, r):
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
		if c.local && st != nil {
			var err error
			if c.user, err = st.User(ctx, store.LocalUserID); err != nil {
				slog.Error("kullanıcı okunamadı", "hata", err)
				writeError(w, http.StatusInternalServerError, "internal")
				return
			}
		}
		if !c.local {
			var token string
			if cookie, err := r.Cookie(cookieName); err == nil {
				token = cookie.Value
			}
			d, err := a.Authenticate(ctx, token)
			switch {
			case err == nil:
				c.device, c.user = &d, d.User
				var release func()
				ctx, release = a.Bind(ctx, d.ID)
				defer release()
				if d.User.ExpiresAt != 0 { // süre dolunca açık bağlantılar da kapanır
					var cancel context.CancelFunc
					ctx, cancel = context.WithDeadline(ctx, time.UnixMilli(d.User.ExpiresAt))
					defer cancel()
				}
			case !errors.Is(err, access.ErrUnauthorized):
				slog.Error("cihaz denetlenemedi", "hata", err)
				writeError(w, http.StatusInternalServerError, "internal")
				return
			}
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(ctx, callerKey{}, c)))
	})
}

// remote isteğin izin verilen uzak adresten, genel internete açılmadan geldiğini söyler.
func remote(a *access.Access, r *http.Request) bool {
	return a != nil && a.RemoteHost() != "" && r.Host == a.RemoteHost() && r.Header.Get("Tailscale-Funnel-Request") == ""
}

// level bir ucu kimin kullanabileceğidir. Sıfır değeri geçersizdir: düzeyi unutulan uç açılmaz.
type level int

const (
	open   level = iota + 1 // eşleşmemiş cihaz da
	guest                   // eşleşmiş herkes
	member                  // misafir olmayan
	owner                   // sahibin cihazları
	local                   // yalnızca bilgisayarın kendisi
)

// allow ucu düzeyine göre korur (ADR-0035).
func allow(need level, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c := callerOf(r)
		have := map[string]level{store.RoleGuest: guest, store.RoleMember: member, store.RoleOwner: owner}[c.user.Role]
		switch {
		case need == open || c.local && need != 0:
		case c.device == nil:
			writeError(w, http.StatusUnauthorized, "unpaired")
			return
		case c.user.Expired():
			writeError(w, http.StatusForbidden, "access_expired")
			return
		case need == local || need == 0:
			writeError(w, http.StatusForbidden, "local_only")
			return
		case have < need:
			writeError(w, http.StatusForbidden, "not_allowed")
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

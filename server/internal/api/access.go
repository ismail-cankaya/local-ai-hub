package api

import (
	"cmp"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"rsc.io/qr"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/access"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/store"
)

func (s *server) session(w http.ResponseWriter, r *http.Request) {
	c := callerOf(r)
	out := map[string]any{"local": c.local, "paired": c.local || c.device != nil, "expired": c.user.Expired()}
	if c.user.ID != "" {
		out["user"] = c.user
	}
	if c.device != nil {
		out["device"] = c.device
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *server) startPairing(w http.ResponseWriter, r *http.Request) {
	host := s.Access.RemoteHost()
	if host == "" {
		writeError(w, http.StatusConflict, "remote_off")
		return
	}
	var in struct{ UserID string }
	if !readJSON(w, r, &in) {
		return
	}
	user, err := s.Store.User(r.Context(), cmp.Or(in.UserID, store.LocalUserID))
	if err == nil && user.Expired() {
		err = store.ErrExpired
	}
	if err != nil {
		fail(w, err)
		return
	}
	code, expires := s.Access.NewCode(user.ID)
	url := "https://" + host + "/pair#" + code
	size, path, err := qrPath(url)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"code": code, "expiresAt": expires.UnixMilli(), "url": url,
		"qr": map[string]any{"size": size, "path": path}})
}

func (s *server) claimPairing(w http.ResponseWriter, r *http.Request) {
	var in struct{ Code, Name string }
	if !readJSON(w, r, &in) {
		return
	}
	if callerOf(r).local {
		writeError(w, http.StatusBadRequest, "already_paired")
		return
	}
	token, err := s.Access.Claim(r.Context(), strings.TrimSpace(in.Code), in.Name)
	if errors.Is(err, access.ErrBadCode) {
		writeError(w, http.StatusForbidden, "bad_code")
		return
	}
	if err != nil {
		fail(w, err)
		return
	}
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: token, Path: "/", MaxAge: 365 * 24 * 3600,
		HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *server) listDevices(w http.ResponseWriter, r *http.Request) {
	devices, err := s.Access.Devices(r.Context())
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"devices": devices})
}

func (s *server) revokeDevice(w http.ResponseWriter, r *http.Request) {
	var in struct{ ID string }
	if !readJSON(w, r, &in) {
		return
	}
	if err := s.Access.Revoke(r.Context(), in.ID); err != nil {
		fail(w, err)
		return
	}
	s.listDevices(w, r)
}

func (s *server) getRemote(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"host": s.Access.RemoteHost(), "port": s.Port,
		"tailscale": access.ReadTailscale(r.Context(), s.Port)})
}

func (s *server) testRemote(w http.ResponseWriter, r *http.Request) {
	if err := s.Access.TestRemote(r.Context()); err != nil {
		slog.Warn("uzak bağlantı denemesi başarısız", "hata", err)
		writeError(w, http.StatusBadGateway, "remote_unreachable")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *server) setRemote(w http.ResponseWriter, r *http.Request) {
	var in struct{ Host string }
	if !readJSON(w, r, &in) {
		return
	}
	err := s.Access.SetRemoteHost(r.Context(), in.Host)
	if errors.Is(err, access.ErrBadHost) {
		writeError(w, http.StatusBadRequest, "bad_host")
		return
	}
	if err != nil {
		fail(w, err)
		return
	}
	s.getRemote(w, r)
}

// qrPath kodu tek bir SVG yolu olarak verir; arayüz görsel dosyası indirmeden çizer.
func qrPath(text string) (size int, path string, err error) {
	code, err := qr.Encode(text, qr.M)
	if err != nil {
		return 0, "", err
	}
	var b strings.Builder
	for y := range code.Size {
		for x := range code.Size {
			if code.Black(x, y) {
				b.WriteString("M" + strconv.Itoa(x) + " " + strconv.Itoa(y) + "h1v1h-1z")
			}
		}
	}
	return code.Size, b.String(), nil
}

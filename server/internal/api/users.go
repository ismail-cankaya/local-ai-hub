package api

import (
	"crypto/rand"
	"log/slog"
	"net/http"
	"slices"
	"time"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/access"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/store"
)

const maxDays = 365

func (s *server) listUsers(w http.ResponseWriter, r *http.Request) {
	list, err := s.Store.Users(r.Context())
	respond(w, err, map[string]any{"users": list})
}

// saveUser kişi ekler ya da değiştirir. days verilirse süre bugünden başlar; misafirin süresi hep vardır.
func (s *server) saveUser(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ID, Name, Role string
		Models         []string
		DailyLimit     int
		Days           *int
	}
	if !readJSON(w, r, &in) || !requireText(w, 60, in.Name) {
		return
	}
	u := store.User{ID: in.ID, Name: in.Name, Role: in.Role, Models: in.Models, DailyLimit: in.DailyLimit}
	if in.ID != "" {
		old, err := s.Store.User(r.Context(), in.ID)
		if err != nil {
			fail(w, err)
			return
		}
		u.ExpiresAt = old.ExpiresAt
	}
	if in.Days != nil {
		if u.ExpiresAt = 0; *in.Days != 0 {
			u.ExpiresAt = time.Now().AddDate(0, 0, *in.Days).UnixMilli()
		}
	}
	if !slices.Contains([]string{store.RoleMember, store.RoleGuest}, u.Role) || u.DailyLimit < 0 || in.Days != nil && (*in.Days < 0 || *in.Days > maxDays) || u.Role == store.RoleGuest && u.ExpiresAt == 0 {
		writeError(w, http.StatusBadRequest, "bad_user")
		return
	}
	if _, err := s.Store.SaveUser(r.Context(), u); err != nil {
		fail(w, err)
		return
	}
	s.listUsers(w, r)
}

// closeUser erişimi hemen bitirir; verisi durur.
func (s *server) closeUser(w http.ResponseWriter, r *http.Request) {
	if err := s.end(r, r.PathValue("id")); err != nil {
		fail(w, err)
		return
	}
	s.listUsers(w, r)
}

func (s *server) end(r *http.Request, id string) error {
	u, err := s.Store.User(r.Context(), id)
	if err != nil {
		return err
	}
	u.ExpiresAt = time.Now().UnixMilli()
	if _, err := s.Store.SaveUser(r.Context(), u); err != nil {
		return err
	}
	return s.Access.RevokeUser(r.Context(), id)
}

func (s *server) deleteUser(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := s.end(r, id); err != nil {
		fail(w, err)
		return
	}
	if s.Runs.ActiveFor(id) || s.Jobs.ActiveFor(id) {
		writeError(w, http.StatusConflict, "user_busy")
		return
	}
	if err := s.Store.DeleteUser(r.Context(), id); err != nil {
		fail(w, err)
		return
	}
	s.listUsers(w, r)
}

func (s *server) listShares(w http.ResponseWriter, r *http.Request) {
	list, err := s.Store.Shares(r.Context(), userOf(r).ID)
	respond(w, err, map[string]any{"shares": list})
}

// shareChat adresi yalnızca bir kez verir; saklanan özetinden geri bulunamaz.
func (s *server) shareChat(w http.ResponseWriter, r *http.Request) {
	var in struct{ Days int }
	if !readJSON(w, r, &in) {
		return
	}
	if in.Days < 1 || in.Days > maxDays {
		writeError(w, http.StatusBadRequest, "bad_request")
		return
	}
	token := rand.Text() + rand.Text()
	err := s.Store.AddShare(r.Context(), userOf(r).ID, r.PathValue("id"), access.Hash(token), time.Now().AddDate(0, 0, in.Days).UnixMilli())
	out := map[string]any{"path": "/shared/" + token}
	if host := s.Access.RemoteHost(); host != "" {
		out["url"] = "https://" + host + "/shared/" + token
	}
	respond(w, err, out)
}

func (s *server) deleteShare(w http.ResponseWriter, r *http.Request) {
	respond(w, s.Store.DeleteShare(r.Context(), userOf(r).ID, r.PathValue("id")), done)
}

func (s *server) readShared(w http.ResponseWriter, r *http.Request) {
	x, messages, err := s.Store.ReadShare(r.Context(), access.Hash(r.PathValue("token")))
	respond(w, err, map[string]any{"title": x.Title, "createdAt": x.CreatedAt, "expiresAt": x.ExpiresAt, "messages": messages})
}

// count sohbet dışında başlayan bir üretimi günlük sayıma ekler.
func (s *server) count(r *http.Request) {
	if err := s.Store.Count(r.Context(), userOf(r).ID); err != nil {
		slog.Error("günlük sayım yazılamadı", "hata", err)
	}
}

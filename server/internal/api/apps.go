package api

import (
	"net/http"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/apps"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/store"
)

const callsShown = 50

func (s *server) listApps(w http.ResponseWriter, r *http.Request) { s.replyApps(w, r, "") }

func (s *server) replyApps(w http.ResponseWriter, r *http.Request, token string) {
	list, err := s.Store.Apps(r.Context(), userOf(r).ID)
	out := map[string]any{"apps": list, "port": s.Port}
	if s.Access != nil && s.Access.RemoteHost() != "" {
		out["host"] = s.Access.RemoteHost()
	}
	if token != "" {
		out["token"] = token // yalnızca bu cevapta görünür
	}
	respond(w, err, out)
}

func (s *server) saveApp(w http.ResponseWriter, r *http.Request) {
	var in store.App
	if !readJSON(w, r, &in) || !requireText(w, 60, in.Name) {
		return
	}
	if in.DailyLimit < 0 {
		writeError(w, http.StatusBadRequest, "bad_request")
		return
	}
	in.UserID = userOf(r).ID
	token, hash := "", ""
	if in.ID == "" {
		token, hash = apps.NewToken()
	}
	if err := s.Store.SaveApp(r.Context(), in, hash); err != nil {
		fail(w, err)
		return
	}
	s.replyApps(w, r, token)
}

func (s *server) deleteApp(w http.ResponseWriter, r *http.Request) {
	if err := s.Store.DeleteApp(r.Context(), userOf(r).ID, r.PathValue("id")); err != nil {
		fail(w, err)
		return
	}
	s.replyApps(w, r, "")
}

func (s *server) appCalls(w http.ResponseWriter, r *http.Request) {
	list, err := s.Store.AppCalls(r.Context(), userOf(r).ID, r.PathValue("id"), callsShown)
	respond(w, err, map[string]any{"calls": list})
}

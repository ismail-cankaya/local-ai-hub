package api

import (
	"net/http"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/websearch"
)

func (s *server) getWebSearch(w http.ResponseWriter, r *http.Request) {
	got, err := s.Search.Settings(r.Context())
	respond(w, err, struct {
		websearch.Settings
		Ready bool `json:"ready"`
	}{got, s.Search.Ready(r.Context())})
}

func (s *server) setWebSearch(w http.ResponseWriter, r *http.Request) {
	var in websearch.Settings
	if !readJSON(w, r, &in) {
		return
	}
	if err := s.Search.Configure(r.Context(), in); err != nil {
		fail(w, err)
		return
	}
	s.getWebSearch(w, r)
}

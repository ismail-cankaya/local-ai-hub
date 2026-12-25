package api

import "net/http"

func (s *server) bridgeState(w http.ResponseWriter, r *http.Request) {
	state, err := s.Bridge.State(r.Context())
	respond(w, err, state)
}

func (s *server) pairBridge(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Code string
		Port int
	}
	if !readJSON(w, r, &in) {
		return
	}
	check, err := s.Bridge.Pair(r.Context(), in.Code, in.Port)
	respond(w, err, map[string]any{"check": check})
}

// confirmBridge remote-control tarafındaki onayı bekler; istek kesilirse eşleşme de bırakılır.
func (s *server) confirmBridge(w http.ResponseWriter, r *http.Request) {
	if err := s.Bridge.Confirm(r.Context()); err != nil {
		fail(w, err)
		return
	}
	s.bridgeState(w, r)
}

func (s *server) forgetBridge(w http.ResponseWriter, r *http.Request) {
	if err := s.Bridge.Forget(r.Context()); err != nil {
		fail(w, err)
		return
	}
	s.bridgeState(w, r)
}

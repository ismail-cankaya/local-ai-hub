package api

import (
	"encoding/base64"
	"net/http"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/documents"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/knowledge"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/store"
)

func (s *server) listCollections(w http.ResponseWriter, r *http.Request) {
	list, err := s.Store.ListCollections(r.Context(), userOf(r).ID)
	respond(w, err, map[string]any{"collections": list})
}

func (s *server) addCollection(w http.ResponseWriter, r *http.Request) {
	var in struct{ Name, Folder string }
	if !readJSON(w, r, &in) || !requireText(w, 60, in.Name) {
		return
	}
	if !s.allowFolder(w, r, in.Folder) {
		return
	}
	c, err := s.Store.AddCollection(r.Context(), userOf(r).ID, in.Name, in.Folder)
	if err == nil && in.Folder != "" {
		s.Knowledge.Wake()
	}
	respond(w, err, map[string]any{"collection": c})
}

func (s *server) renameCollection(w http.ResponseWriter, r *http.Request) {
	var in struct{ Name string }
	if !readJSON(w, r, &in) || !requireText(w, 60, in.Name) {
		return
	}
	respond(w, s.Store.RenameCollection(r.Context(), userOf(r).ID, r.PathValue("id"), in.Name), done)
}

func (s *server) deleteCollection(w http.ResponseWriter, r *http.Request) {
	respond(w, s.Store.DeleteCollection(r.Context(), userOf(r).ID, r.PathValue("id")), done)
}

func (s *server) listItems(w http.ResponseWriter, r *http.Request) {
	c, err := s.Store.GetCollection(r.Context(), userOf(r).ID, r.PathValue("id"))
	if err != nil {
		fail(w, err)
		return
	}
	items, err := s.Store.ListItems(r.Context(), userOf(r).ID, c.ID)
	respond(w, err, map[string]any{"collection": c, "items": items})
}

func (s *server) addItem(w http.ResponseWriter, r *http.Request) {
	var in struct{ Name, Data string }
	if !readJSONUpTo(w, r, &in, documents.MaxBytes*3/2) {
		return
	}
	data, err := base64.StdEncoding.DecodeString(in.Data)
	if err != nil {
		writeError(w, http.StatusBadRequest, "file_broken")
		return
	}
	parts, err := knowledge.Parts(r.Context(), in.Name, data)
	if err != nil {
		fail(w, err)
		return
	}
	item, err := s.Store.PutItem(r.Context(), userOf(r).ID, r.PathValue("id"), store.Item{Name: fileName(in.Name), Size: int64(len(data))}, parts, original(in.Name, data))
	if err == nil {
		s.Knowledge.Wake()
	}
	respond(w, err, map[string]any{"item": item})
}

func (s *server) deleteItem(w http.ResponseWriter, r *http.Request) {
	respond(w, s.Store.DeleteItem(r.Context(), userOf(r).ID, r.PathValue("id"), r.PathValue("item")), done)
}

func (s *server) searchCollection(w http.ResponseWriter, r *http.Request) {
	c, err := s.Store.GetCollection(r.Context(), userOf(r).ID, r.PathValue("id"))
	if err != nil {
		fail(w, err)
		return
	}
	hits, err := s.Knowledge.Search(r.Context(), userOf(r).ID, []string{c.ID}, r.URL.Query().Get("q"))
	if len(hits) > 10 {
		hits = hits[:10]
	}
	respond(w, err, map[string]any{"hits": hits})
}

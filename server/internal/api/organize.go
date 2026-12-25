package api

import (
	"fmt"
	"mime"
	"net/http"
	"strings"
	"time"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/store"
)

// respond hata yoksa value'yu, varsa hatanın kodunu yazar.
func respond(w http.ResponseWriter, err error, value any) {
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, value)
}

var done = map[string]any{"ok": true}

func (s *server) updateChat(w http.ResponseWriter, r *http.Request) {
	var in store.ChatPatch
	if !readJSON(w, r, &in) {
		return
	}
	respond(w, s.Store.UpdateChat(r.Context(), store.LocalUserID, r.PathValue("id"), in), done)
}

func (s *server) trashChat(w http.ResponseWriter, r *http.Request) {
	respond(w, s.Store.TrashChat(r.Context(), store.LocalUserID, r.PathValue("id")), done)
}

func (s *server) restoreChat(w http.ResponseWriter, r *http.Request) {
	respond(w, s.Store.RestoreChat(r.Context(), store.LocalUserID, r.PathValue("id")), done)
}

func (s *server) deleteChat(w http.ResponseWriter, r *http.Request) {
	respond(w, s.Store.DeleteChat(r.Context(), store.LocalUserID, r.PathValue("id")), done)
}

func (s *server) listTrash(w http.ResponseWriter, r *http.Request) {
	chats, err := s.Store.ListTrash(r.Context(), store.LocalUserID)
	respond(w, err, map[string]any{"chats": chats})
}

func (s *server) search(w http.ResponseWriter, r *http.Request) {
	hits, err := s.Store.Search(r.Context(), store.LocalUserID, r.URL.Query().Get("q"))
	respond(w, err, map[string]any{"hits": hits})
}

func (s *server) selectBranch(w http.ResponseWriter, r *http.Request) {
	var in struct{ MessageID string }
	if !readJSON(w, r, &in) {
		return
	}
	respond(w, s.Store.SelectBranch(r.Context(), store.LocalUserID, r.PathValue("id"), in.MessageID), done)
}

// exportChat ekranda görünen dalı Markdown dosyası olarak verir.
func (s *server) exportChat(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	chat, err := s.Store.GetChat(r.Context(), store.LocalUserID, id)
	if err != nil {
		fail(w, err)
		return
	}
	path, err := s.Store.ActivePath(r.Context(), store.LocalUserID, id)
	if err != nil {
		fail(w, err)
		return
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n%s\n", chat.Title, time.UnixMilli(chat.CreatedAt).Format("02.01.2006 15:04"))
	for _, m := range path {
		if m.Role == "user" {
			fmt.Fprintf(&b, "\n## Soru\n\n%s\n", m.Content)
		} else {
			fmt.Fprintf(&b, "\n## Cevap (%s)\n\n%s\n", m.Model, m.Content)
		}
	}
	name := strings.Map(func(c rune) rune {
		if strings.ContainsRune(`\/:*?"<>|`, c) || c < ' ' {
			return '-'
		}
		return c
	}, chat.Title)
	w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name + ".md"}))
	_, _ = w.Write([]byte(b.String()))
}

func (s *server) listFolders(w http.ResponseWriter, r *http.Request) {
	folders, err := s.Store.ListFolders(r.Context(), store.LocalUserID)
	respond(w, err, map[string]any{"folders": folders})
}

func (s *server) addFolder(w http.ResponseWriter, r *http.Request) {
	var in struct{ Name string }
	if !readJSON(w, r, &in) || !requireText(w, 60, in.Name) {
		return
	}
	folder, err := s.Store.AddFolder(r.Context(), store.LocalUserID, in.Name)
	respond(w, err, map[string]any{"folder": folder})
}

func (s *server) renameFolder(w http.ResponseWriter, r *http.Request) {
	var in struct{ Name string }
	if !readJSON(w, r, &in) || !requireText(w, 60, in.Name) {
		return
	}
	respond(w, s.Store.RenameFolder(r.Context(), store.LocalUserID, r.PathValue("id"), in.Name), done)
}

func (s *server) deleteFolder(w http.ResponseWriter, r *http.Request) {
	respond(w, s.Store.DeleteFolder(r.Context(), store.LocalUserID, r.PathValue("id")), done)
}

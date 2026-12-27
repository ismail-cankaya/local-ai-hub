package api

import (
	"fmt"
	"net/http"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/store"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/voice"
)

func (s *server) listStudies(w http.ResponseWriter, r *http.Request) {
	list, err := s.Store.ListStudies(r.Context(), userOf(r).ID)
	respond(w, err, map[string]any{"studies": list})
}

func (s *server) addStudy(w http.ResponseWriter, r *http.Request) {
	var in struct {
		FileID, Kind, Model string
		Count               int
	}
	if !readJSON(w, r, &in) || !requireModel(w, in.Model) {
		return
	}
	if err := s.Store.Allow(r.Context(), userOf(r).ID, in.Model); err != nil {
		fail(w, err)
		return
	}
	x, err := s.Studies.Start(r.Context(), userOf(r).ID, in.FileID, in.Kind, in.Model, in.Count)
	if err == nil {
		s.count(r)
	}
	respond(w, err, map[string]any{"study": x})
}

// study sahibi doğrulanmış set ve maddeleridir.
func (s *server) study(r *http.Request) (store.Study, []store.StudyItem, error) {
	x, err := s.Store.GetStudy(r.Context(), userOf(r).ID, r.PathValue("id"))
	if err != nil {
		return x, nil, err
	}
	items, err := s.Store.StudyItems(r.Context(), x.ID)
	return x, items, err
}

func (s *server) getStudy(w http.ResponseWriter, r *http.Request) {
	x, items, err := s.study(r)
	respond(w, err, map[string]any{"study": x, "items": items})
}

func (s *server) cancelStudy(w http.ResponseWriter, r *http.Request) {
	x, err := s.Store.GetStudy(r.Context(), userOf(r).ID, r.PathValue("id"))
	if err == nil {
		s.Studies.Cancel(x.ID)
	}
	respond(w, err, done)
}

func (s *server) deleteStudy(w http.ResponseWriter, r *http.Request) {
	x, err := s.Store.GetStudy(r.Context(), userOf(r).ID, r.PathValue("id"))
	if err == nil {
		s.Studies.Cancel(x.ID)
		err = s.Store.DeleteStudy(r.Context(), userOf(r).ID, x.ID)
	}
	respond(w, err, done)
}

func (s *server) reviewStudy(w http.ResponseWriter, r *http.Request) {
	var in struct{ Known bool }
	if !readJSON(w, r, &in) {
		return
	}
	n, _ := strconv.Atoi(r.PathValue("n"))
	respond(w, s.Store.ReviewStudy(r.Context(), userOf(r).ID, r.PathValue("id"), n, in.Known), done)
}

// speakStudy özetin n. cümlesini okur; cümle kalmadıysa 204 döner.
func (s *server) speakStudy(w http.ResponseWriter, r *http.Request) {
	n, err := strconv.Atoi(r.URL.Query().Get("n"))
	x, items, itemsErr := s.study(r)
	if itemsErr == nil && (err != nil || n < 0 || x.Kind != "summary") {
		itemsErr = store.ErrNotFound
	}
	if itemsErr == nil && !s.Voice.Ready(r.Context()) {
		itemsErr = voice.ErrNotInstalled
	}
	if itemsErr != nil {
		fail(w, itemsErr)
		return
	}
	var text strings.Builder
	for _, i := range items {
		text.WriteString(i.Answer + "\n\n")
	}
	if sentences := voice.Sentences(text.String()); n < len(sentences) {
		s.speak(w, r, sentences[n])
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) exportStudy(w http.ResponseWriter, r *http.Request) {
	x, items, err := s.study(r)
	if err != nil {
		fail(w, err)
		return
	}
	title := strings.TrimSuffix(x.FileName, path.Ext(x.FileName)) + map[string]string{"cards": ", bilgi kartları", "questions": ", sorular", "summary": ", özet"}[x.Kind]
	s.download(w, r, title, studyText(title, x.Kind, items))
}

// studyText seti Markdown yapar; soruların cevapları sonda ve nottaki yerleriyledir.
func studyText(title, kind string, items []store.StudyItem) string {
	line := func(text string) string {
		return strings.NewReplacer("|", `\|`, "*", `\*`, "_", `\_`, "<", `\<`, "#", `\#`, "`", "\\`").Replace(strings.Join(strings.Fields(text), " "))
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n", line(title))
	switch kind {
	case "summary":
		for _, i := range items {
			b.WriteString(line(i.Answer) + "\n\n")
		}
	case "cards":
		b.WriteString("| Soru | Cevap | Yeri |\n|---|---|---|\n")
		for _, i := range items {
			fmt.Fprintf(&b, "| %s | %s | %s |\n", line(i.Question), line(i.Answer), line(i.Label))
		}
	default:
		for _, i := range items {
			fmt.Fprintf(&b, "%d. %s", i.N, line(i.Question))
			for j, o := range i.Options {
				fmt.Fprintf(&b, "\\\n    %c) %s", 'A'+j, line(o)) // ters bölü satırı kırar
			}
			b.WriteString("\n")
		}
		b.WriteString("\n## Cevaplar\n\n")
		for _, i := range items {
			fmt.Fprintf(&b, "%d. **%c) %s** %s: “%s”\n", i.N, 'A'+max(slices.Index(i.Options, i.Answer), 0), line(i.Answer), line(i.Label), line(i.Quote))
		}
	}
	return b.String()
}

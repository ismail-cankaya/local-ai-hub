package api

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/store"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/voice"
)

func (s *server) getVoice(w http.ResponseWriter, r *http.Request) {
	set, err := s.Voice.Settings(r.Context())
	respond(w, err, struct {
		voice.Settings
		Ready bool `json:"ready"`
	}{set, s.Voice.Ready(r.Context())})
}

func (s *server) setVoice(w http.ResponseWriter, r *http.Request) {
	var in voice.Settings
	if !readJSON(w, r, &in) {
		return
	}
	if err := s.Voice.Set(r.Context(), in); err != nil {
		fail(w, err)
		return
	}
	s.getVoice(w, r)
}

func (s *server) sampleVoice(w http.ResponseWriter, r *http.Request) {
	s.speak(w, r, "Merhaba, ben yerel asistanın. Bugün 25 Aralık, sana nasıl yardım edeyim?")
}

func (s *server) speak(w http.ResponseWriter, r *http.Request, sentence string) {
	wav, err := s.Voice.Speak(r.Context(), sentence)
	if err != nil {
		if r.Context().Err() == nil {
			fail(w, err)
		}
		return
	}
	w.Header().Set("Content-Type", "audio/wav")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(wav)
}

// speakMessage cevabın n. cümlesini okur. Cevap sürüyorsa cümlenin tamamlanmasını bekler; cümle kalmadıysa 204 döner.
func (s *server) speakMessage(w http.ResponseWriter, r *http.Request) {
	n, err := strconv.Atoi(r.URL.Query().Get("n"))
	if err != nil || n < 0 {
		writeError(w, http.StatusNotFound, "not_found")
		return
	}
	if !s.Voice.Ready(r.Context()) {
		fail(w, voice.ErrNotInstalled)
		return
	}
	for {
		text, running, err := s.answer(r.Context(), userOf(r).ID, r.PathValue("id"), r.PathValue("message"))
		if err != nil {
			fail(w, err)
			return
		}
		sentences := voice.Sentences(text)
		switch {
		case n < len(sentences)-1 || (!running && n < len(sentences)):
			s.speak(w, r, sentences[n])
			return
		case !running:
			w.WriteHeader(http.StatusNoContent)
			return
		}
		select {
		case <-time.After(150 * time.Millisecond):
		case <-r.Context().Done():
			return
		}
	}
}

// answer mesajın o andaki metnidir; süren cevapta veritabanından önce akıştan okunur.
func (s *server) answer(ctx context.Context, userID, chatID, messageID string) (text string, running bool, err error) {
	path, err := s.Store.PathTo(ctx, userID, chatID, messageID)
	if err != nil {
		return "", false, err
	}
	if len(path) == 0 || path[len(path)-1].ID != messageID {
		return "", false, store.ErrNotFound
	}
	m := path[len(path)-1]
	if m.Status != store.StatusRunning {
		return m.Content, false, nil
	}
	if sub, ok := s.Runs.Subscribe(m.RunID); ok {
		defer sub.Close()
		return sub.Snapshot, true, nil
	}
	return m.Content, true, nil
}

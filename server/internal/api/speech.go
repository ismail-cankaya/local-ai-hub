package api

import (
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/speech"
)

func (s *server) getSpeech(w http.ResponseWriter, r *http.Request) {
	st, err := s.Speech.State(r.Context())
	respond(w, err, st)
}

func (s *server) setSpeech(w http.ResponseWriter, r *http.Request) {
	var in struct{ Model string }
	if !readJSON(w, r, &in) {
		return
	}
	if err := s.Speech.Select(r.Context(), in.Model); err != nil {
		fail(w, err)
		return
	}
	s.getSpeech(w, r)
}

// readAudio gövdeyi ham WAV olarak okur; base64 bir saatlik kaydı gereksiz büyütürdü.
func readAudio(w http.ResponseWriter, r *http.Request) ([]byte, bool) {
	wav, err := io.ReadAll(http.MaxBytesReader(w, r.Body, speech.MaxBytes))
	var tooBig *http.MaxBytesError
	switch {
	case errors.As(err, &tooBig):
		writeError(w, http.StatusRequestEntityTooLarge, "audio_too_long")
	case err != nil:
		writeError(w, http.StatusBadRequest, "bad_audio")
	}
	return wav, err == nil
}

func (s *server) transcribe(w http.ResponseWriter, r *http.Request) {
	wav, ok := readAudio(w, r)
	if !ok {
		return
	}
	text, err := s.Speech.Transcribe(r.Context(), wav)
	respond(w, err, map[string]string{"text": text})
}

func (s *server) recordSentence(w http.ResponseWriter, r *http.Request) {
	n, err := strconv.Atoi(r.PathValue("n"))
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found")
		return
	}
	wav, ok := readAudio(w, r)
	if !ok {
		return
	}
	if err := s.Speech.Record(n, wav); err != nil {
		fail(w, err)
		return
	}
	s.getSpeech(w, r)
}

func (s *server) measureSpeech(w http.ResponseWriter, r *http.Request) {
	var in struct{ Model string }
	if !readJSON(w, r, &in) {
		return
	}
	if _, err := s.Speech.Measure(r.Context(), in.Model); err != nil {
		fail(w, err)
		return
	}
	s.getSpeech(w, r)
}

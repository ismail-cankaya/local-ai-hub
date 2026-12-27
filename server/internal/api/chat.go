package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"slices"
	"time"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/artifacts"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/bridge"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/browser"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/connections"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/documents"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/engine"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/helpers"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/jobs"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/knowledge"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/paint"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/runs"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/sandbox"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/schedule"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/speech"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/store"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/study"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/tools"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/voice"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/websearch"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/workspace"
)

const maxBody = 1 << 20

func (s *server) models(w http.ResponseWriter, r *http.Request) {
	models, err := s.Engine.Models(r.Context())
	if err != nil {
		slog.Warn("modeller okunamadı", "hata", err)
		writeError(w, http.StatusServiceUnavailable, runs.ErrorCode(err))
		return
	}
	user := userOf(r)
	models = slices.DeleteFunc(slices.Clone(models), func(m engine.Model) bool { return !user.MayUse(m.Name) })
	writeJSON(w, http.StatusOK, map[string]any{"models": models})
}

func (s *server) listChats(w http.ResponseWriter, r *http.Request) {
	chats, err := s.Store.ListChats(r.Context(), userOf(r).ID)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"chats": chats})
}

var clientID = regexp.MustCompile(`^[A-Z2-7]{26}$`)

// goodID istemcinin önerdiği kimliği denetler; boşsa kimliği servis üretir.
func goodID(w http.ResponseWriter, id string) bool {
	if id == "" || clientID.MatchString(id) {
		return true
	}
	writeError(w, http.StatusBadRequest, "bad_request")
	return false
}

func (s *server) createChat(w http.ResponseWriter, r *http.Request) {
	var in store.NewChat
	if !readJSON(w, r, &in) || !requireModel(w, in.Model) || !goodID(w, in.ID) {
		return
	}
	chat, err := s.Store.CreateChatWith(r.Context(), userOf(r).ID, in)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"chat": chat})
}

func (s *server) getChat(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	chat, err := s.Store.GetChat(r.Context(), userOf(r).ID, id)
	if err != nil {
		fail(w, err)
		return
	}
	messages, err := s.Store.ActivePath(r.Context(), userOf(r).ID, id)
	if err != nil {
		fail(w, err)
		return
	}
	job, err := s.Store.ChatJob(r.Context(), userOf(r).ID, id)
	if err != nil {
		fail(w, err)
		return
	}
	space, err := s.Store.ChatWorkspace(r.Context(), userOf(r).ID, id)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"chat": chat, "messages": messages, "job": job, "workspaceId": space.ID})
}

func (s *server) sendMessage(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ID, Content, Model, EditOf, Skill string
		Images, Files                     []string
		Web, Tools, Notify, Spoken        bool
	}
	if !readJSON(w, r, &in) || !requireModel(w, in.Model) || !goodID(w, in.ID) {
		return
	}
	if (in.Web || in.Tools) && userOf(r).Role == store.RoleGuest {
		writeError(w, http.StatusForbidden, "not_allowed")
		return
	}
	if len(in.Images) > maxImages {
		writeError(w, http.StatusBadRequest, "too_many_images")
		return
	}
	if len(in.Files) > maxFiles {
		writeError(w, http.StatusBadRequest, "too_many_files")
		return
	}
	var turn store.Turn
	var err error
	if id := r.PathValue("id"); in.EditOf != "" {
		turn, err = s.Runs.Edit(r.Context(), userOf(r).ID, id, in.EditOf, in.Content, in.Model)
	} else {
		turn, err = s.Runs.SendWith(r.Context(), userOf(r).ID, id, in.Content, in.Model, store.Attachments{ID: in.ID, Images: in.Images, Files: in.Files, Web: in.Web, Tools: in.Tools, Skill: store.Skill{ID: in.Skill}, Notify: in.Notify, Spoken: in.Spoken})
	}
	if errors.Is(err, store.ErrDuplicate) {
		writeJSON(w, http.StatusOK, map[string]any{"duplicate": true})
		return
	}
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, turn)
}

func (s *server) regenerate(w http.ResponseWriter, r *http.Request) {
	var in struct{ Model string }
	if !readJSON(w, r, &in) || !requireModel(w, in.Model) {
		return
	}
	turn, err := s.Runs.Regenerate(r.Context(), userOf(r).ID, r.PathValue("id"), r.PathValue("message"), in.Model)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, turn)
}

func (s *server) cancelRun(w http.ResponseWriter, r *http.Request) {
	run, err := s.Store.GetRun(r.Context(), userOf(r).ID, r.PathValue("id"))
	if err != nil {
		fail(w, err)
		return
	}
	// Üretim bu arada bitmişse istek yine başarılıdır.
	s.Runs.Cancel(run.ID)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *server) streamRun(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if _, err := s.Store.GetRun(r.Context(), userOf(r).ID, id); err != nil {
		fail(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	flush := http.NewResponseController(w)
	event := func(name string, data any) error {
		body, err := json.Marshal(data)
		if err != nil {
			return err
		}
		if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", name, body); err != nil {
			return err
		}
		return flush.Flush()
	}
	type done struct {
		Status    string `json:"status"`
		ErrorCode string `json:"errorCode,omitempty"`
	}

	sub, ok := s.Runs.Subscribe(id)
	if !ok { // bitmiş: sonuç veritabanında
		run, err := s.Store.GetRun(r.Context(), userOf(r).ID, id)
		if err != nil || run.Status == store.StatusRunning {
			return // istemci yeniden bağlanır
		}
		if event("snapshot", map[string]string{"content": run.Content}) == nil {
			_ = event("done", done{run.Status, run.ErrorCode})
		}
		return
	}
	defer sub.Close()
	if event("snapshot", map[string]any{"content": sub.Snapshot, "queued": sub.Queued, "reading": sub.Reading, "sources": sub.Sources, "searchQuery": sub.Query, "calls": sub.Calls}) != nil {
		return
	}
	beat := time.NewTicker(15 * time.Second)
	defer beat.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-beat.C: // model yüklenirken bağlantı açık kalsın
			if _, err := fmt.Fprint(w, ": bekle\n\n"); err != nil || flush.Flush() != nil {
				return
			}
		case ev, open := <-sub.Events:
			if !open {
				return
			}
			if ev.Done {
				_ = event("done", done{ev.Status, ev.ErrorCode})
				return
			}
			if ev.Text == "" {
				if event("state", map[string]any{"queued": ev.Queued, "reading": ev.Reading, "sources": ev.Sources, "searchQuery": ev.Query, "calls": ev.Calls}) != nil {
					return
				}
				continue
			}
			if event("delta", map[string]string{"text": ev.Text}) != nil {
				return
			}
		}
	}
}

func readJSON(w http.ResponseWriter, r *http.Request, out any) bool {
	return readJSONUpTo(w, r, out, maxBody)
}

func readJSONUpTo(w http.ResponseWriter, r *http.Request, out any, limit int64) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit)).Decode(out); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			writeError(w, http.StatusBadRequest, "message_too_long")
		} else {
			writeError(w, http.StatusBadRequest, "invalid_json")
		}
		return false
	}
	return true
}

func requireModel(w http.ResponseWriter, model string) bool {
	if model == "" {
		writeError(w, http.StatusBadRequest, "model_required")
	}
	return model != ""
}

func fail(w http.ResponseWriter, err error) {
	if code := documents.Code(err); code != "" {
		writeError(w, http.StatusBadRequest, code)
		return
	}
	switch {
	case errors.Is(err, store.ErrNotFound), errors.Is(err, tools.ErrUnknown):
		writeError(w, http.StatusNotFound, "not_found")
	case errors.Is(err, store.ErrSkillsFull):
		writeError(w, http.StatusConflict, "skills_full")
	case errors.Is(err, study.ErrInput):
		writeError(w, http.StatusBadRequest, "bad_study")
	case errors.Is(err, study.ErrTooLong):
		writeError(w, http.StatusBadRequest, "study_too_long")
	case errors.Is(err, browser.ErrPrint):
		slog.Error("PDF hazırlanamadı", "hata", err)
		writeError(w, http.StatusServiceUnavailable, "print_failed")
	case errors.Is(err, bridge.ErrOff):
		writeError(w, http.StatusServiceUnavailable, "bridge_off")
	case errors.Is(err, bridge.ErrCode):
		writeError(w, http.StatusBadRequest, "bridge_code")
	case errors.Is(err, bridge.ErrRefused):
		writeError(w, http.StatusConflict, "bridge_refused")
	case errors.Is(err, store.ErrExpired):
		writeError(w, http.StatusForbidden, "access_expired")
	case errors.Is(err, store.ErrModel):
		writeError(w, http.StatusForbidden, "model_not_allowed")
	case errors.Is(err, store.ErrDailyLimit):
		writeError(w, http.StatusTooManyRequests, "daily_limit")
	case errors.Is(err, speech.ErrNotInstalled):
		writeError(w, http.StatusConflict, "speech_missing")
	case errors.Is(err, voice.ErrNotInstalled):
		writeError(w, http.StatusConflict, "voice_missing")
	case errors.Is(err, voice.ErrSettings):
		writeError(w, http.StatusBadRequest, "bad_voice_settings")
	case errors.Is(err, speech.ErrNoRecordings):
		writeError(w, http.StatusConflict, "no_recordings")
	case errors.Is(err, speech.ErrAudio):
		writeError(w, http.StatusBadRequest, "bad_audio")
	case errors.Is(err, speech.ErrFailed), errors.Is(err, voice.ErrFailed), errors.Is(err, helpers.ErrStart):
		slog.Error("yardımcı program işi yapamadı", "hata", err)
		writeError(w, http.StatusBadGateway, "helper_failed")
	case errors.Is(err, paint.ErrNotInstalled):
		writeError(w, http.StatusConflict, "paint_missing")
	case errors.Is(err, paint.ErrInput):
		writeError(w, http.StatusBadRequest, "bad_picture_settings")
	case errors.Is(err, paint.ErrFull):
		writeError(w, http.StatusConflict, "pictures_full")
	case errors.Is(err, schedule.ErrInput):
		writeError(w, http.StatusBadRequest, "bad_schedule")
	case errors.Is(err, workspace.ErrInput), errors.Is(err, workspace.ErrPath):
		writeError(w, http.StatusBadRequest, "bad_workspace")
	case errors.Is(err, workspace.ErrTooBig):
		writeError(w, http.StatusBadRequest, "workspace_too_big")
	case errors.Is(err, workspace.ErrConflict):
		writeError(w, http.StatusConflict, "workspace_conflict")
	case errors.Is(err, workspace.ErrBusy):
		writeError(w, http.StatusConflict, "workspace_busy")
	case errors.Is(err, workspace.ErrNoEnv):
		writeError(w, http.StatusConflict, "no_workspace_env")
	case errors.Is(err, jobs.ErrInput):
		writeError(w, http.StatusBadRequest, "bad_job")
	case errors.Is(err, jobs.ErrState):
		writeError(w, http.StatusConflict, "job_state")
	case errors.Is(err, sandbox.ErrTaken):
		writeError(w, http.StatusConflict, "job_taken")
	case errors.Is(err, connections.ErrInput):
		writeError(w, http.StatusBadRequest, "bad_connection")
	case errors.Is(err, store.ErrStale):
		writeError(w, http.StatusConflict, "artifact_changed")
	case errors.Is(err, artifacts.ErrBusy):
		writeError(w, http.StatusConflict, "edit_running")
	case errors.Is(err, artifacts.ErrSelection):
		writeError(w, http.StatusBadRequest, "bad_selection")
	case errors.Is(err, artifacts.ErrTooLong):
		writeError(w, http.StatusBadRequest, "selection_too_long")
	case errors.Is(err, store.ErrBusy):
		writeError(w, http.StatusConflict, "chat_busy")
	case errors.Is(err, runs.ErrEmpty):
		writeError(w, http.StatusBadRequest, "empty_message")
	case errors.Is(err, runs.ErrNoCall):
		writeError(w, http.StatusConflict, "call_not_waiting")
	case errors.Is(err, runs.ErrDecision):
		writeError(w, http.StatusBadRequest, "bad_decision")
	case errors.Is(err, runs.ErrTooLong):
		writeError(w, http.StatusBadRequest, "message_too_long")
	case errors.Is(err, runs.ErrNoVision):
		writeError(w, http.StatusBadRequest, "no_vision_model")
	case errors.Is(err, knowledge.ErrFolderMissing):
		writeError(w, http.StatusBadRequest, "folder_missing")
	case errors.Is(err, knowledge.ErrFolderTooBroad):
		writeError(w, http.StatusBadRequest, "folder_too_broad")
	case errors.Is(err, websearch.ErrOff):
		writeError(w, http.StatusBadRequest, "web_search_off")
	case errors.Is(err, websearch.ErrAddress):
		writeError(w, http.StatusBadRequest, "web_search_address")
	case errors.Is(err, runs.ErrClosed), errors.Is(err, paint.ErrClosed):
		writeError(w, http.StatusServiceUnavailable, "shutting_down")
	default:
		slog.Error("istek başarısız", "hata", err)
		writeError(w, http.StatusInternalServerError, "internal")
	}
}

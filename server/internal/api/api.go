// Package api HTTP uçlarını ve web arayüzünü sunar.
package api

import (
	"encoding/json"
	"io/fs"
	"net/http"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/access"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/artifacts"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/connections"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/engine"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/evals"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/helpers"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/jobs"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/knowledge"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/library"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/paint"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/runs"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/sandbox"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/schedule"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/speech"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/store"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/tools"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/voice"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/websearch"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/workspace"
)

type Options struct {
	Version string
	Port    string
	Web     fs.FS
	Store   *store.Store
	Engine  engine.Engine
	Runs    *runs.Manager

	ModelStore   engine.ModelStore
	Downloads    *library.Downloads
	Evals        *evals.Runner
	Access       *access.Access
	Knowledge    *knowledge.Index
	Search       *websearch.Searcher
	Artifacts    *artifacts.Editor
	Speech       *speech.Service
	Voice        *voice.Service
	Paint        *paint.Service
	Tools        *tools.Box
	Connections  *connections.Service
	Sandbox      *sandbox.Service
	Jobs         *jobs.Manager
	Schedules    *schedule.Service
	Workspaces   *workspace.Service
	WorkspaceEnv *workspace.WSL

	Helpers         *helpers.Installer
	HelperDownloads *library.Downloads

	Restart func() // servisi süreç içinde yeniden açar
}

type server struct{ Options }

func New(o Options) http.Handler {
	s := &server{o}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/health", s.health)
	mux.HandleFunc("GET /api/v1/models", s.models)
	mux.HandleFunc("POST /api/v1/models", s.startDownload)
	mux.HandleFunc("DELETE /api/v1/models", s.deleteModel)
	mux.HandleFunc("GET /api/v1/session", s.session)
	mux.HandleFunc("POST /api/v1/pairing", localOnly(s.startPairing))
	mux.HandleFunc("POST /api/v1/pairing/claim", s.claimPairing)
	mux.HandleFunc("GET /api/v1/devices", localOnly(s.listDevices))
	mux.HandleFunc("POST /api/v1/devices/revoke", localOnly(s.revokeDevice))
	mux.HandleFunc("GET /api/v1/remote", localOnly(s.getRemote))
	mux.HandleFunc("POST /api/v1/remote", localOnly(s.setRemote))
	mux.HandleFunc("POST /api/v1/remote/test", localOnly(s.testRemote))
	mux.HandleFunc("GET /api/v1/backups", localOnly(s.listBackups))
	mux.HandleFunc("POST /api/v1/backups", localOnly(s.createBackup))
	mux.HandleFunc("POST /api/v1/backups/restore", localOnly(s.restoreBackup))
	mux.HandleFunc("GET /api/v1/evals", s.getEvals)
	mux.HandleFunc("POST /api/v1/evals", s.startEval)
	mux.HandleFunc("POST /api/v1/evals/cancel", s.cancelEval)
	mux.HandleFunc("GET /api/v1/downloads", s.listDownloads)
	mux.HandleFunc("GET /api/v1/system/resources", s.resources)
	mux.HandleFunc("POST /api/v1/system/release-gpu", s.releaseGPU)
	mux.HandleFunc("POST /api/v1/models/load", s.loadModel)
	mux.HandleFunc("POST /api/v1/downloads/cancel", s.cancelDownload)
	mux.HandleFunc("GET /api/v1/chats", s.listChats)
	mux.HandleFunc("POST /api/v1/chats", s.createChat)
	mux.HandleFunc("GET /api/v1/chats/{id}", s.getChat)
	mux.HandleFunc("POST /api/v1/chats/{id}/messages", s.sendMessage)
	mux.HandleFunc("POST /api/v1/chats/{id}/messages/{message}/regenerate", s.regenerate)
	mux.HandleFunc("PATCH /api/v1/chats/{id}", s.updateChat)
	mux.HandleFunc("DELETE /api/v1/chats/{id}", s.trashChat)
	mux.HandleFunc("POST /api/v1/chats/{id}/branch", s.selectBranch)
	mux.HandleFunc("GET /api/v1/chats/{id}/export", s.exportChat)
	mux.HandleFunc("GET /api/v1/search", s.search)
	mux.HandleFunc("GET /api/v1/trash", s.listTrash)
	mux.HandleFunc("POST /api/v1/trash/{id}/restore", s.restoreChat)
	mux.HandleFunc("DELETE /api/v1/trash/{id}", s.deleteChat)
	mux.HandleFunc("GET /api/v1/folders", s.listFolders)
	mux.HandleFunc("POST /api/v1/folders", s.addFolder)
	mux.HandleFunc("PATCH /api/v1/folders/{id}", s.renameFolder)
	mux.HandleFunc("DELETE /api/v1/folders/{id}", s.deleteFolder)
	mux.HandleFunc("GET /api/v1/assistants", s.listAssistants)
	mux.HandleFunc("POST /api/v1/assistants", s.saveAssistant)
	mux.HandleFunc("DELETE /api/v1/assistants/{id}", s.deleteAssistant)
	mux.HandleFunc("GET /api/v1/instructions", s.getInstructions)
	mux.HandleFunc("POST /api/v1/instructions", s.setInstructions)
	mux.HandleFunc("GET /api/v1/prompts", s.listPrompts)
	mux.HandleFunc("POST /api/v1/prompts", s.savePrompt)
	mux.HandleFunc("DELETE /api/v1/prompts/{id}", s.deletePrompt)
	mux.HandleFunc("POST /api/v1/images", s.addImage)
	mux.HandleFunc("GET /api/v1/images/{id}", s.readImage)
	mux.HandleFunc("POST /api/v1/files", s.addFile)
	mux.HandleFunc("GET /api/v1/files/{id}", s.readFile)
	mux.HandleFunc("GET /api/v1/collections", s.listCollections)
	mux.HandleFunc("POST /api/v1/collections", s.addCollection)
	mux.HandleFunc("GET /api/v1/collections/{id}", s.listItems)
	mux.HandleFunc("PATCH /api/v1/collections/{id}", s.renameCollection)
	mux.HandleFunc("DELETE /api/v1/collections/{id}", s.deleteCollection)
	mux.HandleFunc("POST /api/v1/collections/{id}/files", s.addItem)
	mux.HandleFunc("DELETE /api/v1/collections/{id}/items/{item}", s.deleteItem)
	mux.HandleFunc("GET /api/v1/collections/{id}/search", s.searchCollection)
	mux.HandleFunc("GET /api/v1/projects", s.listProjects)
	mux.HandleFunc("POST /api/v1/projects", s.saveProject)
	mux.HandleFunc("DELETE /api/v1/projects/{id}", s.deleteProject)
	mux.HandleFunc("GET /api/v1/memories", s.listMemories)
	mux.HandleFunc("POST /api/v1/memories", s.saveMemory)
	mux.HandleFunc("POST /api/v1/memories/settings", s.setMemorySettings)
	mux.HandleFunc("DELETE /api/v1/memories/{id}", s.deleteMemory)
	mux.HandleFunc("GET /api/v1/web-search", s.getWebSearch)
	mux.HandleFunc("POST /api/v1/web-search", localOnly(s.setWebSearch))
	mux.HandleFunc("GET /api/v1/chats/{id}/artifacts", s.listArtifacts)
	mux.HandleFunc("POST /api/v1/artifacts", s.addArtifact)
	mux.HandleFunc("GET /api/v1/artifacts/{id}", s.getArtifact)
	mux.HandleFunc("DELETE /api/v1/artifacts/{id}", s.deleteArtifact)
	mux.HandleFunc("POST /api/v1/artifacts/{id}/versions", s.addVersion)
	mux.HandleFunc("GET /api/v1/artifacts/{id}/versions/{n}", s.getVersion)
	mux.HandleFunc("POST /api/v1/artifacts/{id}/edit", s.editArtifact)
	mux.HandleFunc("POST /api/v1/artifacts/{id}/edit/cancel", s.cancelEdit)
	mux.HandleFunc("GET /api/v1/artifacts/{id}/preview", s.previewArtifact)
	mux.HandleFunc("GET /api/v1/helpers", s.listHelpers)
	mux.HandleFunc("POST /api/v1/helpers", s.installHelper)
	mux.HandleFunc("POST /api/v1/helpers/cancel", s.cancelHelper)
	mux.HandleFunc("DELETE /api/v1/helpers/{id}", s.removeHelper)
	mux.HandleFunc("GET /api/v1/speech", s.getSpeech)
	mux.HandleFunc("POST /api/v1/speech", s.setSpeech)
	mux.HandleFunc("POST /api/v1/speech/transcribe", s.transcribe)
	mux.HandleFunc("POST /api/v1/speech/test", s.measureSpeech)
	mux.HandleFunc("POST /api/v1/speech/test/{n}", s.recordSentence)
	mux.HandleFunc("GET /api/v1/voice", s.getVoice)
	mux.HandleFunc("POST /api/v1/voice", s.setVoice)
	mux.HandleFunc("GET /api/v1/voice/sample", s.sampleVoice)
	mux.HandleFunc("GET /api/v1/chats/{id}/messages/{message}/speech", s.speakMessage)
	mux.HandleFunc("GET /api/v1/images/{id}/thumbnail", s.thumbnail)
	mux.HandleFunc("GET /api/v1/pictures", s.listPictures)
	mux.HandleFunc("POST /api/v1/pictures", s.startPicture)
	mux.HandleFunc("POST /api/v1/pictures/{id}/cancel", s.cancelPicture)
	mux.HandleFunc("DELETE /api/v1/pictures/{id}", s.deletePicture)
	mux.HandleFunc("GET /api/v1/tools", s.listTools)
	mux.HandleFunc("POST /api/v1/tools", localOnly(s.setTool))
	mux.HandleFunc("GET /api/v1/connections", localOnly(s.listConnections))
	mux.HandleFunc("POST /api/v1/connections", localOnly(s.saveConnection))
	mux.HandleFunc("POST /api/v1/connections/{id}/refresh", localOnly(s.refreshConnection))
	mux.HandleFunc("POST /api/v1/connections/{id}/enabled", localOnly(s.enableConnection))
	mux.HandleFunc("POST /api/v1/connections/{id}/tools", localOnly(s.approveTool))
	mux.HandleFunc("DELETE /api/v1/connections/{id}", localOnly(s.deleteConnection))
	mux.HandleFunc("GET /api/v1/sandbox/frame", s.sandboxFrame)
	mux.HandleFunc("POST /api/v1/sandbox/jobs/{id}/claim", s.claimJob)
	mux.HandleFunc("POST /api/v1/sandbox/jobs/{id}/result", s.finishJob)
	mux.HandleFunc("GET /api/v1/sandbox/packages/{name}", s.sandboxPackage)
	mux.HandleFunc("GET /api/v1/call-files/{id}", s.readCallFile)
	mux.HandleFunc("GET /api/v1/jobs", s.listJobs)
	mux.HandleFunc("POST /api/v1/jobs", s.createJob)
	mux.HandleFunc("POST /api/v1/jobs/{id}", s.decideJob)
	mux.HandleFunc("GET /api/v1/schedules", s.listSchedules)
	mux.HandleFunc("POST /api/v1/schedules", s.addSchedule)
	mux.HandleFunc("PATCH /api/v1/schedules/{id}", s.enableSchedule)
	mux.HandleFunc("DELETE /api/v1/schedules/{id}", s.deleteSchedule)
	mux.HandleFunc("GET /api/v1/workspaces", localOnly(s.listWorkspaces))
	mux.HandleFunc("POST /api/v1/workspaces", localOnly(s.createWorkspace))
	mux.HandleFunc("GET /api/v1/workspaces/{id}", localOnly(s.getWorkspace))
	mux.HandleFunc("PATCH /api/v1/workspaces/{id}", localOnly(s.setWorkspaceCommands))
	mux.HandleFunc("POST /api/v1/workspaces/{id}/apply", localOnly(s.applyWorkspace))
	mux.HandleFunc("POST /api/v1/workspaces/{id}/discard", localOnly(s.discardWorkspace))
	mux.HandleFunc("POST /api/v1/workspaces/{id}/setup", localOnly(s.prepareWorkspace))
	mux.HandleFunc("POST /api/v1/workspace-env", localOnly(s.installWorkspaceEnv))
	mux.HandleFunc("GET /api/v1/tool-calls", s.toolCalls)
	mux.HandleFunc("POST /api/v1/runs/{id}/calls/{call}", s.decideCall)
	mux.HandleFunc("GET /api/v1/events", s.events)
	mux.HandleFunc("GET /api/v1/notifications", s.notifications)
	mux.HandleFunc("GET /api/v1/runs/{id}/stream", s.streamRun)
	mux.HandleFunc("POST /api/v1/runs/{id}/cancel", s.cancelRun)
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusNotFound, "not_found")
	})
	mux.HandleFunc("/", s.web)
	return guard(s.Access, mux)
}

func (s *server) health(w http.ResponseWriter, r *http.Request) {
	out := map[string]any{"status": "ok", "version": s.Version}
	if s.Engine != nil {
		version, err := s.Engine.Version(r.Context())
		state := map[string]any{"name": s.Engine.Name(), "version": version, "ok": err == nil}
		if err != nil {
			state["errorCode"] = runs.ErrorCode(err)
		}
		out["engine"] = state
	}
	writeJSON(w, http.StatusOK, out)
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

// writeError yalnızca kod gönderir; kullanıcıya gösterilen metin arayüzün dil dosyasındadır.
func writeError(w http.ResponseWriter, status int, code string) {
	writeJSON(w, status, map[string]any{"error": map[string]string{"code": code}})
}

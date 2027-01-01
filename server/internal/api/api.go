// Package api HTTP uçlarını ve web arayüzünü sunar.
package api

import (
	"encoding/json"
	"io/fs"
	"net/http"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/access"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/apps"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/artifacts"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/bridge"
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
	"github.com/ismail-cankaya/local-ai-hub/server/internal/study"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/tools"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/update"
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
	Bridge       *bridge.Bridge
	Sandbox      *sandbox.Service
	Jobs         *jobs.Manager
	Studies      *study.Maker
	Schedules    *schedule.Service
	Workspaces   *workspace.Service
	WorkspaceEnv *workspace.WSL
	Apps         *apps.Service

	Helpers         *helpers.Installer
	HelperDownloads *library.Downloads

	Updates *update.Updater
	Print   Printer
	Restart func() // servisi süreç içinde yeniden açar
}

type server struct{ Options }

type route struct {
	pattern string
	level   level
	handle  http.HandlerFunc
}

// routes bütün API uçlarıdır; her uç düzeyiyle yazılır.
func (s *server) routes() []route {
	return []route{
		{"GET /api/v1/health", guest, s.health},
		{"GET /api/v1/models", guest, s.models},
		{"POST /api/v1/models", owner, s.startDownload},
		{"DELETE /api/v1/models", owner, s.deleteModel},
		{"GET /api/v1/session", open, s.session},
		{"POST /api/v1/pairing", local, s.startPairing},
		{"POST /api/v1/pairing/claim", open, s.claimPairing},
		{"GET /api/v1/devices", local, s.listDevices},
		{"POST /api/v1/devices/revoke", local, s.revokeDevice},
		{"GET /api/v1/remote", local, s.getRemote},
		{"POST /api/v1/remote", local, s.setRemote},
		{"POST /api/v1/remote/test", local, s.testRemote},
		{"GET /api/v1/backups", local, s.listBackups},
		{"POST /api/v1/backups", local, s.createBackup},
		{"POST /api/v1/backups/restore", local, s.restoreBackup},
		{"GET /api/v1/evals", owner, s.getEvals},
		{"POST /api/v1/evals", owner, s.startEval},
		{"POST /api/v1/evals/cancel", owner, s.cancelEval},
		{"GET /api/v1/downloads", owner, s.listDownloads},
		{"GET /api/v1/system/resources", owner, s.resources},
		{"POST /api/v1/system/release-gpu", owner, s.releaseGPU},
		{"GET /api/v1/models/context", owner, s.getContext},
		{"POST /api/v1/models/context", owner, s.setContext},
		{"POST /api/v1/models/load", owner, s.loadModel},
		{"POST /api/v1/downloads/cancel", owner, s.cancelDownload},
		{"GET /api/v1/chats", guest, s.listChats},
		{"POST /api/v1/chats", guest, s.createChat},
		{"GET /api/v1/chats/{id}", guest, s.getChat},
		{"POST /api/v1/chats/{id}/messages", guest, s.sendMessage},
		{"POST /api/v1/chats/{id}/messages/{message}/regenerate", guest, s.regenerate},
		{"PATCH /api/v1/chats/{id}", guest, s.updateChat},
		{"DELETE /api/v1/chats/{id}", guest, s.trashChat},
		{"POST /api/v1/chats/{id}/branch", guest, s.selectBranch},
		{"GET /api/v1/chats/{id}/export", guest, s.exportChat},
		{"GET /api/v1/search", guest, s.search},
		{"GET /api/v1/trash", guest, s.listTrash},
		{"POST /api/v1/trash/{id}/restore", guest, s.restoreChat},
		{"DELETE /api/v1/trash/{id}", guest, s.deleteChat},
		{"GET /api/v1/folders", guest, s.listFolders},
		{"POST /api/v1/folders", guest, s.addFolder},
		{"PATCH /api/v1/folders/{id}", guest, s.renameFolder},
		{"DELETE /api/v1/folders/{id}", guest, s.deleteFolder},
		{"GET /api/v1/assistants", member, s.listAssistants},
		{"POST /api/v1/assistants", member, s.saveAssistant},
		{"DELETE /api/v1/assistants/{id}", member, s.deleteAssistant},
		{"GET /api/v1/instructions", member, s.getInstructions},
		{"POST /api/v1/instructions", member, s.setInstructions},
		{"GET /api/v1/prompts", member, s.listPrompts},
		{"POST /api/v1/prompts", member, s.savePrompt},
		{"DELETE /api/v1/prompts/{id}", member, s.deletePrompt},
		{"POST /api/v1/images", guest, s.addImage},
		{"GET /api/v1/images/{id}", guest, s.readImage},
		{"POST /api/v1/files", guest, s.addFile},
		{"GET /api/v1/files/{id}", guest, s.readFile},
		{"GET /api/v1/collections", member, s.listCollections},
		{"POST /api/v1/collections", member, s.addCollection},
		{"GET /api/v1/collections/{id}", member, s.listItems},
		{"PATCH /api/v1/collections/{id}", member, s.renameCollection},
		{"DELETE /api/v1/collections/{id}", member, s.deleteCollection},
		{"POST /api/v1/collections/{id}/files", member, s.addItem},
		{"DELETE /api/v1/collections/{id}/items/{item}", member, s.deleteItem},
		{"GET /api/v1/collections/{id}/search", member, s.searchCollection},
		{"GET /api/v1/projects", member, s.listProjects},
		{"POST /api/v1/projects", member, s.saveProject},
		{"DELETE /api/v1/projects/{id}", member, s.deleteProject},
		{"GET /api/v1/memories", member, s.listMemories},
		{"POST /api/v1/memories", member, s.saveMemory},
		{"POST /api/v1/memories/settings", member, s.setMemorySettings},
		{"DELETE /api/v1/memories/{id}", member, s.deleteMemory},
		{"GET /api/v1/web-search", member, s.getWebSearch},
		{"POST /api/v1/web-search", local, s.setWebSearch},
		{"GET /api/v1/chats/{id}/artifacts", guest, s.listArtifacts},
		{"POST /api/v1/artifacts", guest, s.addArtifact},
		{"GET /api/v1/artifacts/{id}", guest, s.getArtifact},
		{"DELETE /api/v1/artifacts/{id}", guest, s.deleteArtifact},
		{"POST /api/v1/artifacts/{id}/versions", guest, s.addVersion},
		{"GET /api/v1/artifacts/{id}/versions/{n}", guest, s.getVersion},
		{"POST /api/v1/artifacts/{id}/edit", guest, s.editArtifact},
		{"POST /api/v1/artifacts/{id}/edit/cancel", guest, s.cancelEdit},
		{"GET /api/v1/artifacts/{id}/preview", guest, s.previewArtifact},
		{"GET /api/v1/artifacts/{id}/export", guest, s.exportArtifact},
		{"GET /api/v1/helpers", owner, s.listHelpers},
		{"POST /api/v1/helpers", owner, s.installHelper},
		{"POST /api/v1/helpers/cancel", owner, s.cancelHelper},
		{"DELETE /api/v1/helpers/{id}", owner, s.removeHelper},
		{"GET /api/v1/speech", guest, s.getSpeech},
		{"POST /api/v1/speech", owner, s.setSpeech},
		{"POST /api/v1/speech/transcribe", guest, s.transcribe},
		{"POST /api/v1/speech/test", owner, s.measureSpeech},
		{"POST /api/v1/speech/test/{n}", owner, s.recordSentence},
		{"GET /api/v1/voice", guest, s.getVoice},
		{"POST /api/v1/voice", owner, s.setVoice},
		{"GET /api/v1/voice/sample", owner, s.sampleVoice},
		{"GET /api/v1/chats/{id}/messages/{message}/speech", guest, s.speakMessage},
		{"GET /api/v1/images/{id}/thumbnail", guest, s.thumbnail},
		{"GET /api/v1/pictures", member, s.listPictures},
		{"POST /api/v1/pictures", member, s.startPicture},
		{"POST /api/v1/pictures/{id}/cancel", member, s.cancelPicture},
		{"DELETE /api/v1/pictures/{id}", member, s.deletePicture},
		{"GET /api/v1/studies", member, s.listStudies},
		{"POST /api/v1/studies", member, s.addStudy},
		{"GET /api/v1/studies/{id}", member, s.getStudy},
		{"DELETE /api/v1/studies/{id}", member, s.deleteStudy},
		{"POST /api/v1/studies/{id}/cancel", member, s.cancelStudy},
		{"POST /api/v1/studies/{id}/items/{n}/review", member, s.reviewStudy},
		{"GET /api/v1/studies/{id}/speech", member, s.speakStudy},
		{"GET /api/v1/studies/{id}/export", member, s.exportStudy},
		{"GET /api/v1/tools", member, s.listTools},
		{"POST /api/v1/tools", local, s.setTool},
		{"GET /api/v1/skills", member, s.listSkills},
		{"POST /api/v1/skills", member, s.saveSkill},
		{"DELETE /api/v1/skills/{id}", member, s.deleteSkill},
		{"GET /api/v1/bridge", local, s.bridgeState},
		{"POST /api/v1/bridge/pair", local, s.pairBridge},
		{"POST /api/v1/bridge/confirm", local, s.confirmBridge},
		{"DELETE /api/v1/bridge", local, s.forgetBridge},
		{"GET /api/v1/connections", local, s.listConnections},
		{"POST /api/v1/connections", local, s.saveConnection},
		{"POST /api/v1/connections/{id}/refresh", local, s.refreshConnection},
		{"POST /api/v1/connections/{id}/enabled", local, s.enableConnection},
		{"POST /api/v1/connections/{id}/tools", local, s.approveTool},
		{"DELETE /api/v1/connections/{id}", local, s.deleteConnection},
		{"GET /api/v1/sandbox/frame", member, s.sandboxFrame},
		{"POST /api/v1/sandbox/jobs/{id}/claim", member, s.claimJob},
		{"POST /api/v1/sandbox/jobs/{id}/result", member, s.finishJob},
		{"GET /api/v1/sandbox/packages/{name}", member, s.sandboxPackage},
		{"GET /api/v1/call-files/{id}", member, s.readCallFile},
		{"GET /api/v1/jobs", member, s.listJobs},
		{"POST /api/v1/jobs", member, s.createJob},
		{"POST /api/v1/jobs/{id}", member, s.decideJob},
		{"GET /api/v1/schedules", member, s.listSchedules},
		{"POST /api/v1/schedules", member, s.addSchedule},
		{"PUT /api/v1/schedules/{id}", member, s.editSchedule},
		{"PATCH /api/v1/schedules/{id}", member, s.enableSchedule},
		{"DELETE /api/v1/schedules/{id}", member, s.deleteSchedule},
		{"GET /api/v1/workspaces", local, s.listWorkspaces},
		{"POST /api/v1/workspaces", local, s.createWorkspace},
		{"GET /api/v1/workspaces/{id}", local, s.getWorkspace},
		{"PATCH /api/v1/workspaces/{id}", local, s.setWorkspaceCommands},
		{"POST /api/v1/workspaces/{id}/apply", local, s.applyWorkspace},
		{"POST /api/v1/workspaces/{id}/discard", local, s.discardWorkspace},
		{"POST /api/v1/workspaces/{id}/refresh", local, s.refreshWorkspace},
		{"POST /api/v1/workspaces/{id}/setup", local, s.prepareWorkspace},
		{"POST /api/v1/workspace-env", local, s.installWorkspaceEnv},
		{"GET /api/v1/tool-calls", member, s.toolCalls},
		{"POST /api/v1/runs/{id}/calls/{call}", member, s.decideCall},
		{"GET /api/v1/events", guest, s.events},
		{"GET /api/v1/notifications", guest, s.notifications},
		{"GET /api/v1/runs/{id}/stream", guest, s.streamRun},
		{"POST /api/v1/runs/{id}/cancel", guest, s.cancelRun},
		{"GET /api/v1/users", owner, s.listUsers},
		{"POST /api/v1/users", owner, s.saveUser},
		{"POST /api/v1/users/{id}/close", owner, s.closeUser},
		{"DELETE /api/v1/users/{id}", local, s.deleteUser},
		{"GET /api/v1/apps", local, s.listApps},
		{"POST /api/v1/apps", local, s.saveApp},
		{"DELETE /api/v1/apps/{id}", local, s.deleteApp},
		{"GET /api/v1/apps/{id}/calls", local, s.appCalls},
		{"GET /api/v1/update", owner, s.updateState},
		{"POST /api/v1/update/check", owner, s.checkUpdate},
		{"POST /api/v1/update/install", owner, s.installUpdate},
		{"GET /api/v1/app", guest, s.appInfo},
		{"GET /api/v1/app/file", guest, s.appFile},
		{"GET /api/v1/shares", member, s.listShares},
		{"POST /api/v1/chats/{id}/share", member, s.shareChat},
		{"DELETE /api/v1/shares/{id}", member, s.deleteShare},
		{"GET /api/v1/shared/{token}", open, s.readShared},
	}
}

func New(o Options) http.Handler {
	s := &server{o}
	mux := http.NewServeMux()
	for _, x := range s.routes() {
		mux.HandleFunc(x.pattern, allow(x.level, x.handle))
	}
	mux.HandleFunc("/api/", allow(guest, func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusNotFound, "not_found")
	}))
	mux.HandleFunc("/", s.web)
	var door http.Handler
	if s.Apps != nil {
		door = s.Apps
	}
	return guard(s.Access, s.Store, door, mux)
}

func (s *server) health(w http.ResponseWriter, r *http.Request) {
	out := map[string]any{"status": "ok", "version": s.Version}
	if s.Store != nil {
		if _, err := s.Store.SchemaVersion(r.Context()); err != nil {
			out["status"] = "store_failed" // güncelleme denemesi de buna bakar
		}
	}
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

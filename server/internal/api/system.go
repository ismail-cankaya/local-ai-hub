package api

import (
	"net/http"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/engine"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/hardware"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/runs"
)

func (s *server) resources(w http.ResponseWriter, r *http.Request) {
	gpus := hardware.ReadGPUs(r.Context())
	memory, err := hardware.ReadMemory()
	if err != nil {
		fail(w, err)
		return
	}
	disk, err := hardware.ReadDisk(hardware.ModelsDir())
	if err != nil {
		fail(w, err)
		return
	}
	loaded := []engine.LoadedModel{}
	if s.ModelStore != nil {
		if l, err := s.ModelStore.Loaded(r.Context()); err == nil {
			loaded = l
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"loaded": loaded,
		"gpus":   gpus, "memory": memory, "disk": disk,
		"onBattery": hardware.OnBattery(), "limits": hardware.LimitsFor(gpus, memory),
	})
}

func (s *server) loadModel(w http.ResponseWriter, r *http.Request) {
	var in struct{ Model string }
	if !readJSON(w, r, &in) || !requireModel(w, in.Model) {
		return
	}
	if s.Runs.Busy() {
		writeError(w, http.StatusConflict, "gpu_busy")
		return
	}
	if err := s.ModelStore.Load(r.Context(), in.Model, s.Runs.ContextTokens()); err != nil {
		writeError(w, http.StatusBadGateway, runs.ErrorCode(err))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// releaseGPU bellekteki bütün modelleri boşaltır; Open WebUI'nin yüklediği de buna dahildir.
func (s *server) releaseGPU(w http.ResponseWriter, r *http.Request) {
	if s.Runs.Busy() {
		writeError(w, http.StatusConflict, "gpu_busy")
		return
	}
	loaded, err := s.ModelStore.Loaded(r.Context())
	for _, m := range loaded {
		if err == nil {
			err = s.ModelStore.Unload(r.Context(), m.Name)
		}
	}
	if err != nil {
		writeError(w, http.StatusBadGateway, runs.ErrorCode(err))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

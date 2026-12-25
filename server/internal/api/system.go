package api

import (
	"net/http"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/hardware"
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
	writeJSON(w, http.StatusOK, map[string]any{
		"gpus": gpus, "memory": memory, "disk": disk,
		"onBattery": hardware.OnBattery(), "limits": hardware.LimitsFor(gpus, memory),
	})
}

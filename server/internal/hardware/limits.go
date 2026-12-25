package hardware

import (
	"strconv"
	"strings"
)

type GPU struct {
	Name       string  `json:"name"`
	Total      int64   `json:"total"`
	Used       int64   `json:"used"`
	PowerLimit float64 `json:"powerLimit,omitempty"` // watt
}

type Memory struct {
	Total int64 `json:"total"`
	Free  int64 `json:"free"`
}

// Limits çalışabilecek en büyük model dosyası boyutlarıdır (ADR-0008).
type Limits struct {
	GPU int64 `json:"gpu"` // tamamen karta sığar
	Any int64 `json:"any"` // işlemciyle paylaşarak çalışır
}

const overhead = 1.13 // bağlam ve çalışma payı, ölçülen

func LimitsFor(gpus []GPU, m Memory) Limits {
	var vram int64
	for _, g := range gpus {
		vram = max(vram, g.Total)
	}
	usable := float64(vram) * 0.75
	return Limits{GPU: int64(usable / overhead), Any: int64((usable + float64(m.Total)*0.5) / overhead)}
}

// parseGPUs "ad, toplam MiB, kullanılan MiB, güç sınırı" satırlarını okur; adda virgül olabilir.
func parseGPUs(csv string) []GPU {
	out := []GPU{}
	for line := range strings.Lines(csv) {
		f := strings.Split(strings.TrimSpace(line), ", ")
		if len(f) < 4 {
			continue
		}
		n := len(f)
		total, err1 := strconv.ParseInt(f[n-3], 10, 64)
		used, err2 := strconv.ParseInt(f[n-2], 10, 64)
		if err1 != nil || err2 != nil {
			continue
		}
		power, _ := strconv.ParseFloat(f[n-1], 64)
		out = append(out, GPU{Name: strings.Join(f[:n-3], ", "), Total: total << 20, Used: used << 20, PowerLimit: power})
	}
	return out
}

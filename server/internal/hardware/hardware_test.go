package hardware

import (
	"path/filepath"
	"testing"
)

func TestReadDiskWorksForMissingFolder(t *testing.T) {
	d, err := ReadDisk(filepath.Join(t.TempDir(), "yok", "daha", "yok"))
	if err != nil || d.Free <= 0 || d.Total < d.Free {
		t.Fatalf("%+v %v", d, err)
	}
}

func TestParseGPUs(t *testing.T) {
	got := parseGPUs("NVIDIA GeForce RTX 3070 Ti Laptop GPU, 8192, 6527, 30.00\r\nKart, 2, 4096, 1, [N/A]\n")
	if len(got) != 2 {
		t.Fatalf("%+v", got)
	}
	if got[0] != (GPU{Name: "NVIDIA GeForce RTX 3070 Ti Laptop GPU", Total: 8192 << 20, Used: 6527 << 20, PowerLimit: 30}) {
		t.Errorf("%+v", got[0])
	}
	if got[1] != (GPU{Name: "Kart, 2", Total: 4096 << 20, Used: 1 << 20}) {
		t.Errorf("%+v", got[1])
	}
}

func TestLimitsMatchMeasuredModels(t *testing.T) {
	const gb = 1 << 30
	l := LimitsFor([]GPU{{Total: 8 * gb}}, Memory{Total: 32 * gb})
	qwen25, qwen3vl := int64(436*gb/100), int64(577*gb/100)
	if qwen25 > l.GPU {
		t.Error("tamamı karta sığan model sığmaz sayıldı")
	}
	if qwen3vl <= l.GPU || qwen3vl > l.Any {
		t.Error("kısmen sığan model yanlış sınıflandı")
	}
	if 40*gb <= l.Any {
		t.Error("40 GB'lık model çalışır sayıldı")
	}
	if l := LimitsFor(nil, Memory{Total: 16 * gb}); l.GPU != 0 || l.Any <= 0 {
		t.Errorf("kartsız: %+v", l)
	}
}

func TestReadMemory(t *testing.T) {
	m, err := ReadMemory()
	if err != nil || m.Total <= 0 || m.Free <= 0 || m.Free > m.Total {
		t.Fatalf("%+v %v", m, err)
	}
}

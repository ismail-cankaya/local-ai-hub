// Package hardware bilgisayarın kaynaklarını salt okunur ölçer.
package hardware

import (
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"
)

type Disk struct {
	Path  string `json:"path"`
	Free  int64  `json:"free"`
	Total int64  `json:"total"`
}

// ModelsDir Ollama'nın model klasörüdür.
func ModelsDir() string {
	if dir := os.Getenv("OLLAMA_MODELS"); dir != "" {
		return dir
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".ollama", "models")
}

func ReadDisk(path string) (Disk, error) {
	d := Disk{Path: path}
	for { // klasör henüz yoksa üst klasörün diski ölçülür
		if _, err := os.Stat(path); err == nil || filepath.Dir(path) == path {
			break
		}
		path = filepath.Dir(path)
	}
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return d, err
	}
	var free, total uint64
	err = windows.GetDiskFreeSpaceEx(p, &free, &total, nil)
	d.Free, d.Total = int64(free), int64(total)
	return d, err
}

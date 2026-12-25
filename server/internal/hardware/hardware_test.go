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

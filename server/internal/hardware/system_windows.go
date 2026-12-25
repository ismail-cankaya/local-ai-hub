package hardware

import (
	"context"
	"os/exec"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	kernel32     = windows.NewLazySystemDLL("kernel32.dll")
	memoryStatus = kernel32.NewProc("GlobalMemoryStatusEx")
	powerStatus  = kernel32.NewProc("GetSystemPowerStatus")
)

func ReadMemory() (Memory, error) {
	var s struct {
		length, load                                                                     uint32
		total, free, pageTotal, pageFree, virtualTotal, virtualFree, extendedVirtualFree uint64
	}
	s.length = uint32(unsafe.Sizeof(s))
	if ok, _, err := memoryStatus.Call(uintptr(unsafe.Pointer(&s))); ok == 0 {
		return Memory{}, err
	}
	return Memory{Total: int64(s.total), Free: int64(s.free)}, nil
}

// OnBattery dizüstü pilde mi söyler; pilde ekran kartının gücü kısılır.
func OnBattery() bool {
	var s struct {
		ac, flag, percent, saver byte
		life, fullLife           uint32
	}
	ok, _, _ := powerStatus.Call(uintptr(unsafe.Pointer(&s)))
	return ok != 0 && s.ac == 0
}

// ReadGPUs NVIDIA kartlarını okur; kart ya da sürücü yoksa boş liste döner.
func ReadGPUs(ctx context.Context) []GPU {
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "nvidia-smi", "--query-gpu=name,memory.total,memory.used,enforced.power.limit", "--format=csv,noheader,nounits")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	out, err := cmd.Output()
	if err != nil {
		return []GPU{}
	}
	return parseGPUs(string(out))
}

package voice

import (
	"syscall"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

// toANSI C programlarının argümanlara yaptığı çevrimi yapar.
func toANSI(t *testing.T, text string) string {
	t.Helper()
	wide, err := windows.UTF16FromString(text)
	if err != nil {
		t.Fatal(err)
	}
	out := make([]byte, 4*len(wide))
	proc := windows.NewLazySystemDLL("kernel32.dll").NewProc("WideCharToMultiByte")
	n, _, err := proc.Call(uintptr(windows.GetACP()), 0, uintptr(unsafe.Pointer(&wide[0])), uintptr(len(wide)-1), uintptr(unsafe.Pointer(&out[0])), uintptr(len(out)), 0, 0)
	if n == 0 {
		t.Fatal(err.(syscall.Errno))
	}
	return string(out[:n])
}

func TestAnsiKeepsEveryTurkishLetter(t *testing.T) {
	all := "çğıöşüÇĞİÖŞÜâîû “tırnak” … € –"
	got, err := ansi(all)
	if err != nil || toANSI(t, got) != all {
		t.Fatalf("%q %v", toANSI(t, got), err)
	}
}

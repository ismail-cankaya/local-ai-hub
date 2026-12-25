package helpers

import (
	"os/exec"

	"golang.org/x/sys/windows"
)

// Group bir programı ve açtığı alt programları birlikte kapatır.
type Group struct{ handle windows.Handle }

// Contain programın açılış ayarını yapar; açıldıktan sonra Add çağrılmalıdır.
func Contain(cmd *exec.Cmd) (*Group, error) {
	h, err := newJob()
	hide(cmd)
	return &Group{h}, err
}

func (g *Group) Add(pid int) error { return assign(g.handle, pid) }

// Close içindeki bütün programları kapatır.
func (g *Group) Close() { _ = windows.CloseHandle(g.handle) }

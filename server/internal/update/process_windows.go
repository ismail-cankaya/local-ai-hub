package update

import (
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

// quiet alt sürece ayrı pencere açtırmaz; durdurma isteği girdi kapatılarak iletilir.
func quiet(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
}

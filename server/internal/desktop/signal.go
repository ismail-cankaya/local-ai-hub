// Package desktop servisi Windows'a yerleştirir: açılışta başlatma, tepsi, kurulum ve kaldırma (ADR-0044).
package desktop

import (
	"context"
	"net"

	"golang.org/x/sys/windows"
)

// Sinyaller süreçler arasında adı kapı numarasını taşıyan Windows olaylarıyla gider; ağ ucu açılmaz.
const (
	StopService = "stop"  // servis düzgünce kapansın
	YieldPort   = "yield" // girişten önce açılan servis, işi bitince yerini oturumdakine bıraksın
	CloseTray   = "tray"  // tepsi programı servisiyle birlikte kapansın
	ShowPage    = "show"  // açık olan tepsi programı sayfayı göstersin
)

func eventName(addr, signal string) (*uint16, error) {
	_, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	// Global: girişten önceki oturumla kullanıcının oturumu birbirini görsün.
	return windows.UTF16PtrFromString(`Global\local-ai-hub-` + port + "-" + signal)
}

// Listen sinyal her geldiğinde kanala yazar; ctx bitince bırakır. first, adı ilk açanın bu süreç olduğunu söyler.
func Listen(ctx context.Context, addr, signal string) (got <-chan struct{}, first bool, err error) {
	name, err := eventName(addr, signal)
	if err != nil {
		return nil, false, err
	}
	h, err := windows.CreateEvent(nil, 0, 0, name)
	if h == 0 {
		return nil, false, err
	}
	first = err == nil // ad varsa tutamaç yine gelir, hata ERROR_ALREADY_EXISTS olur
	end, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		_ = windows.CloseHandle(h)
		return nil, false, err
	}
	out := make(chan struct{}, 1)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			n, err := windows.WaitForMultipleObjects([]windows.Handle{h, end}, false, windows.INFINITE)
			if err != nil || n != windows.WAIT_OBJECT_0 {
				return
			}
			select {
			case out <- struct{}{}:
			default:
			}
		}
	}()
	go func() {
		<-ctx.Done()
		_ = windows.SetEvent(end)
		<-done
		_ = windows.CloseHandle(end)
		_ = windows.CloseHandle(h)
	}()
	return out, first, nil
}

// Signal dinleyen bir süreç varsa sinyali iletir.
func Signal(addr, signal string) bool {
	name, err := eventName(addr, signal)
	if err != nil {
		return false
	}
	h, err := windows.OpenEvent(windows.EVENT_MODIFY_STATE, false, name)
	if err != nil {
		return false
	}
	defer func() { _ = windows.CloseHandle(h) }()
	return windows.SetEvent(h) == nil
}

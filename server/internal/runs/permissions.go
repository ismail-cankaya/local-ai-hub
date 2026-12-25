package runs

import (
	"errors"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/tools"
)

// Kullanıcının bekleyen araç çağrısına verdiği karar.
const (
	AllowOnce = "once"
	AllowChat = "chat"
	Deny      = "deny"
)

var (
	ErrNoCall   = errors.New("onay bekleyen böyle bir çağrı yok")
	ErrDecision = errors.New("bu karar verilemez")
)

// approval izin kuralının tamamıdır (ADR-0028). private, sohbete kullanıcının dosyalarından içerik girdiğini söyler.
func approval(level tools.Level, granted, private bool) (ask, canRemember bool) {
	switch level {
	case tools.Read:
		return false, false
	case tools.Network:
		return private || !granted, !private
	default:
		return true, false
	}
}

type pending struct {
	call        string
	canRemember bool
	decided     chan string
}

// Decide onay bekleyen çağrıya kullanıcının kararını iletir.
func (m *Manager) Decide(runID, callID, decision string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	l, ok := m.active[runID]
	if !ok || l.pending == nil || l.pending.call != callID {
		return ErrNoCall
	}
	if decision != AllowOnce && decision != Deny && (decision != AllowChat || !l.pending.canRemember) {
		return ErrDecision
	}
	l.pending.decided <- decision // tamponlu ve tek karar: hiç beklemez
	l.pending = nil
	return nil
}

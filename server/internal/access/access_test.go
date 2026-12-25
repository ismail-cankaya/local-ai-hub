package access

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/store"
)

var ctx = context.Background()

func setup(t *testing.T) (*Access, *time.Time) {
	t.Helper()
	s, err := store.Open(filepath.Join(t.TempDir(), "hub.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	a := New(s)
	clock := time.Now()
	a.now = func() time.Time { return clock }
	return a, &clock
}

func wrong(code string) string {
	if code == "000000" {
		return "000001"
	}
	return "000000"
}

func TestPairedDeviceIsRecognisedUntilRevoked(t *testing.T) {
	a, _ := setup(t)
	code, _ := a.NewCode(store.LocalUserID)
	token, err := a.Claim(ctx, code, "Telefon")
	if err != nil {
		t.Fatal(err)
	}
	d, err := a.Authenticate(ctx, token)
	if err != nil || d.Name != "Telefon" {
		t.Fatalf("%+v %v", d, err)
	}
	stream, stop := a.Bind(ctx, d.ID)
	defer stop()
	if err := a.Revoke(ctx, d.ID); err != nil {
		t.Fatal(err)
	}
	select {
	case <-stream.Done():
	case <-time.After(time.Second):
		t.Fatal("iptal açık akışı kesmedi")
	}
	if _, err := a.Authenticate(ctx, token); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("iptal edilen cihaz girdi: %v", err)
	}
	list, _ := a.Devices(ctx)
	if len(list) != 0 {
		t.Fatalf("%+v", list)
	}
}

func TestCodeWorksOnce(t *testing.T) {
	a, _ := setup(t)
	code, _ := a.NewCode(store.LocalUserID)
	_, _ = a.Claim(ctx, code, "a")
	if _, err := a.Claim(ctx, code, "b"); !errors.Is(err, ErrBadCode) {
		t.Fatalf("%v", err)
	}
}

func TestFiveWrongCodesCloseThePairing(t *testing.T) {
	a, _ := setup(t)
	code, _ := a.NewCode(store.LocalUserID)
	for range 5 {
		if _, err := a.Claim(ctx, wrong(code), "x"); !errors.Is(err, ErrBadCode) {
			t.Fatal(err)
		}
	}
	if _, err := a.Claim(ctx, code, "x"); !errors.Is(err, ErrBadCode) {
		t.Fatal("beş yanlıştan sonra doğru kod kabul edildi")
	}
}

func TestCodeExpires(t *testing.T) {
	a, clock := setup(t)
	code, _ := a.NewCode(store.LocalUserID)
	*clock = clock.Add(5*time.Minute + time.Second)
	if _, err := a.Claim(ctx, code, "x"); !errors.Is(err, ErrBadCode) {
		t.Fatal("süresi geçen kod kabul edildi")
	}
}

func TestNoCodeMeansNoPairing(t *testing.T) {
	a, _ := setup(t)
	if _, err := a.Claim(ctx, "", "x"); !errors.Is(err, ErrBadCode) {
		t.Fatal("kod üretilmeden eşleşti")
	}
}

func TestRemoteHostRules(t *testing.T) {
	a, _ := setup(t)
	for _, h := range []string{"evil.com", "a.ts.net.evil.com", "https://pc.tail1.ts.net", "pc.tail1.ts.net/x", "ts.net"} {
		if err := a.SetRemoteHost(ctx, h); !errors.Is(err, ErrBadHost) {
			t.Errorf("%s kabul edildi", h)
		}
	}
	if err := a.SetRemoteHost(ctx, "pc.tail1.ts.net"); err != nil || a.RemoteHost() != "pc.tail1.ts.net" {
		t.Fatal(err)
	}
	if again := New(a.store); again.RemoteHost() != "pc.tail1.ts.net" {
		t.Fatal("adres kalıcı değil")
	}
	if err := a.SetRemoteHost(ctx, ""); err != nil || a.RemoteHost() != "" {
		t.Fatal("uzaktan erişim kapatılamadı")
	}
}

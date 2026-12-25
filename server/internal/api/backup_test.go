package api

import (
	"path/filepath"
	"testing"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/store"
)

func TestBackupEndpoints(t *testing.T) {
	s, err := store.Open(filepath.Join(t.TempDir(), "hub.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	restarted := false
	h := New(Options{Web: testWeb(), Store: s, Restart: func() { restarted = true }})
	list := call(t, h, "POST", "/api/v1/backups", `{}`, 200)["backups"].([]any)
	if len(list) != 1 {
		t.Fatalf("%v", list)
	}
	call(t, h, "POST", "/api/v1/backups/restore", `{"name":"../hub.db"}`, 404)
	if restarted {
		t.Fatal("geçersiz adda yeniden başladı")
	}
	name := list[0].(map[string]any)["name"].(string)
	call(t, h, "POST", "/api/v1/backups/restore", `{"name":"`+name+`"}`, 200)
	if !restarted {
		t.Fatal("servis yeniden açılmadı")
	}
}

func TestRemoteDeviceCannotTouchBackups(t *testing.T) {
	h, a := remoteServer(t)
	code, _ := a.NewCode(store.LocalUserID)
	token, err := a.Claim(t.Context(), code, "T")
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/api/v1/backups", "/api/v1/backups/restore"} {
		if w := do(h, "POST", path, `{}`, fromRemote(cookieName+"="+token)); w.Code != 403 {
			t.Errorf("%s: %d", path, w.Code)
		}
	}
}

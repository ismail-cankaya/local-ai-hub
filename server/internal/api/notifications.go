package api

import (
	"net/http"
	"strconv"
	"time"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/store"
)

const maxNotificationWait = 50 * time.Second // telefon operatörleri sessiz bağlantıyı yaklaşık bir dakikada keser

// notifications kaldığı yerden sonraki haberleri verir. wait varsa ve iş sürüyorsa haber gelene, iş bitene ya da süre dolana dek bekler;
// after hiç verilmemişse yalnızca son numarayı döner, eski haberler yeni telefona yağmaz.
func (s *server) notifications(w http.ResponseWriter, r *http.Request) {
	wake, stop := s.Store.Watch() // ilk okumadan önce: arada gelen kaçmasın
	defer stop()
	q := r.URL.Query()
	number := func(key string) (n int64, ok bool) {
		if q.Get(key) == "" {
			return 0, true
		}
		n, err := strconv.ParseInt(q.Get(key), 10, 64)
		return n, err == nil && n >= 0
	}
	after, ok := number("after")
	wait, ok2 := number("wait")
	if !ok || !ok2 {
		writeError(w, http.StatusBadRequest, "bad_request")
		return
	}
	limit := time.NewTimer(min(time.Duration(min(wait, 60))*time.Second, maxNotificationWait))
	defer limit.Stop()
	for {
		running := s.Runs.Active() || s.Jobs.Active() // listeden önce: arada biten işin haberi listede olur
		list, last, err := s.Store.NotificationsAfter(r.Context(), store.LocalUserID, after)
		if err != nil {
			fail(w, err)
			return
		}
		if !q.Has("after") {
			list = list[:0]
		}
		done := !running || len(list) > 0 || wait == 0 || after > last || !q.Has("after") // after > last: yedekten dönülmüş, istemci numarasını düzeltsin
		if !done {
			select {
			case <-wake:
				continue
			case <-limit.C:
			case <-r.Context().Done():
				return
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{"notifications": list, "last": last, "running": running})
		return
	}
}

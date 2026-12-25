package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/store"
)

// events sohbetlerdeki değişiklikleri akıtır. Tarayıcı yeniden bağlanınca Last-Event-ID
// gönderir ve kaçırdıklarını alır; hiç numara vermeyen istemci yalnızca yenileri görür.
func (s *server) events(w http.ResponseWriter, r *http.Request) {
	wake, stop := s.Store.Watch() // ilk okumadan önce: arada değişen kaçmasın
	defer stop()
	work, done := s.Sandbox.Watch()
	defer done()

	from := r.Header.Get("Last-Event-ID")
	if from == "" {
		from = r.URL.Query().Get("after")
	}
	last, err := s.Store.LastChange(r.Context())
	if err != nil {
		fail(w, err)
		return
	}
	after, err := strconv.ParseInt(from, 10, 64)
	if err != nil || after > last { // yedekten dönülünce numaralar geri gider
		after = last
	}
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	flush := http.NewResponseController(w)
	fmt.Fprint(w, ": açık\n\n")
	beat := time.NewTicker(25 * time.Second)
	defer beat.Stop()
	for {
		changes, err := s.Store.ChangesAfter(r.Context(), store.LocalUserID, after)
		if err != nil {
			return
		}
		for _, c := range changes {
			body, _ := json.Marshal(c)
			fmt.Fprintf(w, "id: %d\nevent: change\ndata: %s\n\n", c.Seq, body)
			after = c.Seq
		}
		for _, id := range s.Sandbox.Waiting(store.LocalUserID) {
			fmt.Fprintf(w, "event: python\ndata: {\"id\":%q}\n\n", id)
		}
		if flush.Flush() != nil {
			return
		}
		select {
		case <-wake:
		case <-work:
		case <-beat.C:
			fmt.Fprint(w, ": bekle\n\n")
		case <-r.Context().Done():
			return
		}
	}
}

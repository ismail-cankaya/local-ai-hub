package runs

import (
	"testing"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/store"
)

func TestPrivateContentIsJudgedByOrigin(t *testing.T) {
	calls := func(names ...string) (out []store.Message) {
		for _, n := range names {
			out = append(out, store.Message{Calls: []store.ToolCall{{Name: n, Private: true, Status: store.CallDone}}})
		}
		return out
	}
	for _, c := range []struct {
		path   []store.Message
		origin string
		want   bool
	}{
		{nil, "takvim", false},
		{calls("takvim__oku"), "takvim", false}, // kendi verisi kendisine dönebilir
		{calls("takvim__oku"), "github", true},
		{calls("takvim__oku"), "", true}, // web araması
		{calls("read_file"), "takvim", true},
		{calls("read_file"), "", true},
	} {
		if got := privateOrigins(c.path).besides(c.origin); got != c.want {
			t.Errorf("%+v %q: %v", c.path, c.origin, got)
		}
	}
}

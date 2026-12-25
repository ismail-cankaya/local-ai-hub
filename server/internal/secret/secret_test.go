package secret

import (
	"strings"
	"testing"
)

func TestProtectRoundTrip(t *testing.T) {
	enc, err := Protect("tvly-çok-gizli")
	if err != nil || strings.Contains(enc, "gizli") {
		t.Fatalf("%q %v", enc, err)
	}
	if got, err := Reveal(enc); err != nil || got != "tvly-çok-gizli" {
		t.Fatalf("%q %v", got, err)
	}
	if _, err := Reveal("bozuk"); err == nil {
		t.Fatal("bozuk veri açıldı")
	}
}

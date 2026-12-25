package tools

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/store"
)

func TestCalculate(t *testing.T) {
	for in, want := range map[string]string{
		"240 * 0.85": "204", "0.1 + 0.2": "0.3", "2 + 3 * 4": "14", "(2+3)*4": "20", "-2^2": "-4", "2^-2": "0.25",
		"2^3^2": "512", "10 % 3": "1", "240 * 15%": "36", "sqrt(144) + 1": "13", "1/3": "0.3333333333", "7 ÷ 2 × 3": "10.5",
		"2 ** 10": "1024", "123456789012345678901234567890 + 1": "123456789012345678901234567891",
	} {
		if got, err := Calculate(in); err != nil || got != want {
			t.Errorf("%s = %q, %v; beklenen %q", in, got, err, want)
		}
	}
	for _, in := range []string{"", "2 +", "1/0", "0^-1", "2 2", "(1", "rm -rf", "1..2", "sqrt(-1)", "9^9^9^9", "5 % 0"} {
		if got, err := Calculate(in); err == nil {
			t.Errorf("%q kabul edildi: %s", in, got)
		}
	}
}

func TestDisabledToolIsNotAvailable(t *testing.T) {
	ctx := context.Background()
	s, err := store.Open(filepath.Join(t.TempDir(), "hub.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	never := func(context.Context, Call) bool { return false }
	b := NewBox(s, Tool{Name: "a"}, Tool{Name: "b"}, Tool{Name: "c", Ready: never})
	if err := b.SetEnabled(ctx, "a", false); err != nil {
		t.Fatal(err)
	}
	got, err := b.Available(ctx, Call{})
	if err != nil || len(got) != 1 || got[0].Name != "b" {
		t.Fatal(got, err)
	}
	if err := b.SetEnabled(ctx, "a", true); err != nil {
		t.Fatal(err)
	}
	if got, _ := b.Available(ctx, Call{}); len(got) != 2 {
		t.Fatal(got)
	}
	if err := b.SetEnabled(ctx, "yok", true); !errors.Is(err, ErrUnknown) {
		t.Fatal(err)
	}
}

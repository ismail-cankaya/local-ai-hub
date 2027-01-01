package browser

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/documents"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/export"
)

func TestPrintMakesReadablePDFAndLeavesNothing(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "boşluklu ad")
	b := New(Options{Dir: dir})
	if b.path == "" {
		t.Skip("tarayıcı yok")
	}
	data, err := b.Print(t.Context(), export.Page("Ders", "# İklim ğüşıöç\n\n| a | b |\n|---|---|\n| bir | iki |", nil))
	if err != nil {
		t.Fatal(err)
	}
	parts, err := documents.Extract(t.Context(), "a.pdf", data)
	if text := fmt.Sprint(parts); err != nil || !strings.Contains(text, "İklim ğüşıöç") || !strings.Contains(text, "iki") {
		t.Fatal(text, err)
	}
	if left, _ := os.ReadDir(dir); len(left) != 0 {
		t.Fatal(left)
	}
}

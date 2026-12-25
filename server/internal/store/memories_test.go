package store

import (
	"strings"
	"testing"
)

func TestOnlyApprovedMemoriesAreUsed(t *testing.T) {
	s, _ := open(t)
	c := must(s.CreateChat(ctx, LocalUserID, "m"))
	used := func(chat, text string) bool {
		return strings.Contains(must(s.Instructions(ctx, LocalUserID, chat)), text)
	}
	m := must(s.AddMemory(ctx, LocalUserID, "Kısa cevap sever", false))
	sug := must(s.AddMemory(ctx, LocalUserID, "Ankara'da yaşar", true))
	if !used(c.ID, "Kısa cevap") || used(c.ID, "Ankara") {
		t.Fatal(must(s.Instructions(ctx, LocalUserID, c.ID)))
	}
	if err := s.UpdateMemory(ctx, LocalUserID, sug.ID, "Ankara'da çalışır"); err != nil || !used(c.ID, "Ankara'da çalışır") {
		t.Fatalf("onaylanan öneri kullanılmıyor: %v", err)
	}
	if err := s.DeleteMemory(ctx, LocalUserID, m.ID); err != nil || used(c.ID, "Kısa cevap") {
		t.Fatalf("silinen kullanılıyor: %v", err)
	}
	off := must(s.CreateChatWith(ctx, LocalUserID, NewChat{Model: "m", MemoryOff: true}))
	if used(off.ID, "Ankara") {
		t.Fatal("hafızasız sohbet hafızayı gördü")
	}
}

func TestMemoryIsNotDuplicatedAndStaysWithinLimit(t *testing.T) {
	s, _ := open(t)
	a := must(s.AddMemory(ctx, LocalUserID, "Aynı", true))
	b := must(s.AddMemory(ctx, LocalUserID, "Aynı", false)) // açıkça istenen, öneriyi onaylar
	if a.ID != b.ID || b.Suggested {
		t.Fatalf("%+v %+v", a, b)
	}
	if c := must(s.AddMemory(ctx, LocalUserID, "Aynı", true)); c.Suggested {
		t.Fatal("onaylı bilgi öneriye döndü")
	}
	for i := range 40 {
		must(s.AddMemory(ctx, LocalUserID, strings.Repeat("x", 90)+string(rune('a'+i%26))+string(rune('a'+i/26)), false))
	}
	c := must(s.CreateChat(ctx, LocalUserID, "m"))
	if n := len([]rune(must(s.Instructions(ctx, LocalUserID, c.ID)))); n > maxMemoryText+200 {
		t.Fatalf("%d karakter", n)
	}
}

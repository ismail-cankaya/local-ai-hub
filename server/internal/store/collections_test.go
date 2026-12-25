package store

import (
	"errors"
	"testing"
)

func TestDeletingACollectionKeepsChatsAndRemovesTheIndex(t *testing.T) {
	s, _ := open(t)
	c := must(s.AddCollection(ctx, LocalUserID, "Notlar", ""))
	f := must(s.PutItem(ctx, LocalUserID, c.ID, Item{Name: "a.txt", Size: 1}, []FilePart{{Label: "satır 1-1", Text: "elma"}}, nil))
	chat := must(s.CreateChatWith(ctx, LocalUserID, NewChat{Model: "m", CollectionID: c.ID}))
	if got := must(s.SearchWords(ctx, LocalUserID, []string{c.ID}, []string{"elma"}, 5)); len(got) != 1 || got[0].FileID != f.FileID {
		t.Fatalf("%+v", got)
	}
	if got := must(s.SearchWords(ctx, "baska", []string{c.ID}, []string{"elma"}, 5)); len(got) != 0 {
		t.Fatal("başkasının havuzu göründü")
	}
	if err := s.DeleteCollection(ctx, LocalUserID, c.ID); err != nil {
		t.Fatal(err)
	}
	if got := must(s.GetChat(ctx, LocalUserID, chat.ID)); got.CollectionID != "" {
		t.Fatalf("%+v", got)
	}
	var n int
	_ = s.db.QueryRow(`SELECT (SELECT count(*) FROM files) + (SELECT count(*) FROM file_parts) + (SELECT count(*) FROM part_search WHERE part_search MATCH 'elma')`).Scan(&n)
	if n != 0 {
		t.Fatalf("%d kayıt kaldı", n)
	}
	if _, err := s.CreateChatWith(ctx, LocalUserID, NewChat{Model: "m", CollectionID: "yok"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("%v", err)
	}
}

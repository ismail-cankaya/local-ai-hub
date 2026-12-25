package store

import (
	"errors"
	"strings"
	"testing"
)

func TestProjectKnowledgeStaysInside(t *testing.T) {
	s, _ := open(t)
	a := must(s.SaveProject(ctx, LocalUserID, Project{Name: "A", Instructions: "A talimatı"}, ""))
	b := must(s.SaveProject(ctx, LocalUserID, Project{Name: "B"}, ""))
	must(s.PutItem(ctx, LocalUserID, a.CollectionID, Item{Name: "a.txt"}, []FilePart{{Label: "satır 1-1", Text: "gizli elma"}}, nil))
	inA := must(s.CreateChatWith(ctx, LocalUserID, NewChat{Model: "m", ProjectID: a.ID}))
	inB := must(s.CreateChatWith(ctx, LocalUserID, NewChat{Model: "m", ProjectID: b.ID}))
	find := func(chat string) int {
		c := must(s.ChatPools(ctx, LocalUserID, chat))
		return len(must(s.SearchWords(ctx, LocalUserID, c.All(), []string{"elma"}, 5)))
	}
	if find(inA.ID) != 1 || find(inB.ID) != 0 {
		t.Fatalf("A=%d B=%d", find(inA.ID), find(inB.ID))
	}
	if len(must(s.ListCollections(ctx, LocalUserID))) != 0 {
		t.Fatal("proje havuzu genel listede")
	}
	// Projenin havuzu başka sohbete bağlanamaz.
	if _, err := s.CreateChatWith(ctx, LocalUserID, NewChat{Model: "m", CollectionID: a.CollectionID}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("%v", err)
	}
	if err := s.UpdateChat(ctx, LocalUserID, inB.ID, ChatPatch{CollectionID: &a.CollectionID}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("%v", err)
	}
	if got := must(s.Instructions(ctx, LocalUserID, inA.ID)); !strings.Contains(got, "A talimatı") {
		t.Fatalf("%q", got)
	}
	// Sohbet taşınınca yeni projenin bilgisini görür.
	if err := s.UpdateChat(ctx, LocalUserID, inB.ID, ChatPatch{ProjectID: &a.ID}); err != nil || find(inB.ID) != 1 {
		t.Fatalf("%v %d", err, find(inB.ID))
	}
}

func TestDeletingAProjectKeepsItsChats(t *testing.T) {
	s, _ := open(t)
	p := must(s.SaveProject(ctx, LocalUserID, Project{Name: "A"}, ""))
	must(s.PutItem(ctx, LocalUserID, p.CollectionID, Item{Name: "a.txt"}, []FilePart{{Label: "x", Text: "elma"}}, nil))
	c := must(s.CreateChatWith(ctx, LocalUserID, NewChat{Model: "m", ProjectID: p.ID}))
	if err := s.DeleteCollection(ctx, LocalUserID, p.CollectionID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("proje havuzu tek başına silindi: %v", err)
	}
	p.Name = "Yeni"
	must(s.SaveProject(ctx, LocalUserID, p, ""))
	if l := must(s.ListProjects(ctx, LocalUserID)); len(l) != 1 || l[0].Name != "Yeni" || l[0].CollectionID != p.CollectionID {
		t.Fatalf("%+v", l)
	}
	if err := s.DeleteProject(ctx, LocalUserID, p.ID); err != nil {
		t.Fatal(err)
	}
	if got := must(s.GetChat(ctx, LocalUserID, c.ID)); got.ProjectID != "" {
		t.Fatalf("%+v", got)
	}
	var n int
	_ = s.db.QueryRow(`SELECT (SELECT count(*) FROM collections) + (SELECT count(*) FROM files)`).Scan(&n)
	if n != 0 {
		t.Fatalf("%d kayıt kaldı", n)
	}
}

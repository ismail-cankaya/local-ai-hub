package store

import (
	"fmt"
	"strings"
	"testing"
)

func TestNotificationsAreTrimmedAndDeletedWithChat(t *testing.T) {
	s, _ := open(t)
	c, err := s.CreateChat(ctx, LocalUserID, "m")
	if err != nil {
		t.Fatal(err)
	}
	for i := range maxNotifications + 5 {
		if err := s.AddNotification(ctx, LocalUserID, c.ID, fmt.Sprint(i)+strings.Repeat("ş", 500), StatusComplete, "m"); err != nil {
			t.Fatal(err)
		}
	}
	list, last, err := s.NotificationsAfter(ctx, LocalUserID, 0)
	if err != nil || len(list) != maxNotifications || last != list[len(list)-1].ID {
		t.Fatalf("sayı=%d son=%d hata=%v", len(list), last, err)
	}
	if n := len([]rune(list[0].Body)); n != maxNotificationBody {
		t.Errorf("gövde %d karakter", n)
	}
	if list, _, _ := s.NotificationsAfter(ctx, LocalUserID, last); len(list) != 0 {
		t.Error("okunanlar yeniden gelmemeli")
	}
	if err := s.TrashChat(ctx, LocalUserID, c.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteChat(ctx, LocalUserID, c.ID); err != nil {
		t.Fatal(err)
	}
	if list, _, _ := s.NotificationsAfter(ctx, LocalUserID, 0); len(list) != 0 {
		t.Error("silinen sohbetin bildirimi kalmamalı")
	}
}

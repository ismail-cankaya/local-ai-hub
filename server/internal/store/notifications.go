package store

import "context"

const (
	maxNotifications    = 200
	maxNotificationBody = 240
)

// Notification biten uzun bir işin haberidir (ADR-0022).
type Notification struct {
	ID        int64  `json:"id"`
	ChatID    string `json:"chatId"`
	Title     string `json:"title"` // sohbetin bugünkü adı
	Status    string `json:"status"`
	Model     string `json:"model"`
	Body      string `json:"body"`
	CreatedAt int64  `json:"createdAt"`
}

// AddNotification haberi kaydeder, eskileri atar ve bekleyenleri uyandırır.
func (s *Store) AddNotification(ctx context.Context, userID, chatID, body, status, model string) error {
	if r := []rune(body); len(r) > maxNotificationBody {
		body = string(r[:maxNotificationBody])
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO notifications (user_id, chat_id, status, model, body, created_at) VALUES (?, ?, ?, ?, ?, ?)`, userID, chatID, status, model, body, now())
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `DELETE FROM notifications WHERE user_id = ?1 AND id NOT IN (SELECT id FROM notifications WHERE user_id = ?1 ORDER BY id DESC LIMIT ?2)`, userID, maxNotifications)
	s.notify()
	return err
}

// NotificationsAfter verilen numaradan sonrakileri ve son numarayı verir. Çöpteki sohbetler görünmez.
func (s *Store) NotificationsAfter(ctx context.Context, userID string, after int64) (list []Notification, last int64, err error) {
	if err = s.db.QueryRowContext(ctx, `SELECT coalesce(max(id), 0) FROM notifications WHERE user_id = ?`, userID).Scan(&last); err != nil {
		return nil, 0, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT n.id, n.chat_id, c.title, n.status, n.model, n.body, n.created_at FROM notifications n JOIN chats c ON c.id = n.chat_id
		WHERE n.user_id = ? AND n.id > ? AND n.id <= ? AND c.deleted_at IS NULL ORDER BY n.id`, userID, after, last)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	list = []Notification{}
	for rows.Next() {
		var n Notification
		if err := rows.Scan(&n.ID, &n.ChatID, &n.Title, &n.Status, &n.Model, &n.Body, &n.CreatedAt); err != nil {
			return nil, 0, err
		}
		list = append(list, n)
	}
	return list, last, rows.Err()
}

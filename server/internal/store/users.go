package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"time"
)

const (
	RoleOwner  = "owner"
	RoleMember = "member"
	RoleGuest  = "guest"
)

var (
	ErrExpired    = errors.New("erişim süresi doldu")
	ErrModel      = errors.New("bu model kullanıcıya açık değil")
	ErrDailyLimit = errors.New("günlük sınır doldu")
)

// User sistemi kullanan kişidir (ADR-0035).
type User struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	Role       string   `json:"role"`
	Models     []string `json:"models"`     // boş: hepsi
	DailyLimit int      `json:"dailyLimit"` // 0: sınırsız
	ExpiresAt  int64    `json:"expiresAt"`  // 0: süresiz
	CreatedAt  int64    `json:"createdAt"`
	UsedToday  int      `json:"usedToday"`
}

func (u User) Expired() bool { return u.ExpiresAt != 0 && now() >= u.ExpiresAt }

func (u User) MayUse(model string) bool {
	return len(u.Models) == 0 || slices.Contains(u.Models, model)
}

func today() string { return time.Now().Format(time.DateOnly) }

const userColumns = `u.id, u.name, u.role, u.models, u.daily_limit, u.expires_at, u.created_at, coalesce((SELECT count FROM daily_usage WHERE user_id = u.id AND day = ?), 0)`

func scanUser(row interface{ Scan(...any) error }, extra ...any) (u User, err error) {
	var models string
	err = row.Scan(append([]any{&u.ID, &u.Name, &u.Role, &models, &u.DailyLimit, &u.ExpiresAt, &u.CreatedAt, &u.UsedToday}, extra...)...)
	if errors.Is(err, sql.ErrNoRows) {
		return u, ErrNotFound
	}
	if err == nil {
		err = json.Unmarshal([]byte(models), &u.Models)
	}
	return u, err
}

func (s *Store) User(ctx context.Context, id string) (User, error) {
	return scanUser(s.db.QueryRowContext(ctx, `SELECT `+userColumns+` FROM users u WHERE u.id = ?`, today(), id))
}

// Users ilk sırada sahip olmak üzere herkesi verir.
func (s *Store) Users(ctx context.Context) ([]User, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+userColumns+` FROM users u ORDER BY u.id <> ?, u.created_at, u.rowid`, today(), LocalUserID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []User{}
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// SaveUser ID boşsa yeni kişi ekler. Sahip değiştirilemez.
func (s *Store) SaveUser(ctx context.Context, u User) (User, error) {
	if u.Models == nil {
		u.Models = []string{}
	}
	models, err := json.Marshal(u.Models)
	if err != nil {
		return u, err
	}
	if u.ID == "" {
		u.ID, u.CreatedAt = rand.Text(), now()
		_, err = s.db.ExecContext(ctx, `INSERT INTO users (id, name, role, models, daily_limit, expires_at, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			u.ID, u.Name, u.Role, string(models), u.DailyLimit, u.ExpiresAt, u.CreatedAt)
		return u, err
	}
	if err := oneRow(s.db.ExecContext(ctx, `UPDATE users SET name = ?, role = ?, models = ?, daily_limit = ?, expires_at = ? WHERE id = ? AND role <> 'owner'`,
		u.Name, u.Role, string(models), u.DailyLimit, u.ExpiresAt, u.ID)); err != nil {
		return u, err
	}
	return s.User(ctx, u.ID)
}

// Allow kişinin şu anda bu modelle üretim başlatıp başlatamayacağını söyler.
func (s *Store) Allow(ctx context.Context, userID, model string) error {
	u, err := s.User(ctx, userID)
	switch {
	case err != nil:
		return err
	case u.Expired():
		return ErrExpired
	case u.DailyLimit > 0 && u.UsedToday >= u.DailyLimit:
		return ErrDailyLimit
	case !u.MayUse(model): // sonda: görsel üretimi yalnızca bunu yok sayar
		return ErrModel
	}
	return nil
}

// Count günlük sayıma bir üretim ekler.
func (s *Store) Count(ctx context.Context, userID string) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO daily_usage (user_id, day, count) VALUES (?, ?, 1) ON CONFLICT DO UPDATE SET count = count + 1`, userID, today())
	return err
}

// DeleteUser kişiyi ve ona ait her şeyi siler.
func (s *Store) DeleteUser(ctx context.Context, id string) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		// Kayıtlar birbirine bağlı; bütünlük işlemin sonunda denetlenir.
		if _, err := tx.ExecContext(ctx, `PRAGMA defer_foreign_keys = ON`); err != nil {
			return err
		}
		if err := oneRow(tx.ExecContext(ctx, `UPDATE users SET name = '' WHERE id = ? AND role <> 'owner'`, id)); err != nil {
			return err
		}
		tables, err := column(ctx, tx, `SELECT m.name FROM sqlite_master m WHERE m.type = 'table' AND EXISTS (SELECT 1 FROM pragma_table_info(m.name) WHERE name = 'user_id')`)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM search WHERE chat_id IN (SELECT id FROM chats WHERE user_id = ?)`, id); err != nil {
			return err
		}
		for _, t := range tables {
			if _, err := tx.ExecContext(ctx, `DELETE FROM "`+t+`" WHERE user_id = ?`, id); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM settings WHERE key LIKE '%:' || ?`, id); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `DELETE FROM users WHERE id = ?`, id)
		return err
	})
}

// userKey kişiye özel ayarın anahtarıdır; sahibinki eski sürümlerdeki adını korur.
func userKey(userID, key string) string {
	if userID == LocalUserID {
		return key
	}
	return key + ":" + userID
}

func (s *Store) UserSetting(ctx context.Context, userID, key string) (string, error) {
	return s.Setting(ctx, userKey(userID, key))
}

func (s *Store) SetUserSetting(ctx context.Context, userID, key, value string) error {
	return s.SetSetting(ctx, userKey(userID, key), value)
}

// Share salt okunur paylaşılan sohbettir.
type Share struct {
	ID        string `json:"id"`
	ChatID    string `json:"chatId"`
	Title     string `json:"title"`
	CreatedAt int64  `json:"createdAt"`
	ExpiresAt int64  `json:"expiresAt"`
}

// AddShare sohbetin o anki hâlini paylaşır.
func (s *Store) AddShare(ctx context.Context, userID, chatID, tokenHash string, expiresAt int64) error {
	return oneRow(s.db.ExecContext(ctx, `INSERT INTO shares (id, user_id, chat_id, leaf_id, token_hash, created_at, expires_at)
		SELECT ?, user_id, id, active_leaf_id, ?, ?, ? FROM chats WHERE id = ? AND user_id = ? AND deleted_at IS NULL AND active_leaf_id IS NOT NULL`,
		rand.Text(), tokenHash, now(), expiresAt, chatID, userID))
}

func (s *Store) Shares(ctx context.Context, userID string) ([]Share, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT s.id, s.chat_id, c.title, s.created_at, s.expires_at FROM shares s JOIN chats c ON c.id = s.chat_id
		WHERE s.user_id = ? AND s.expires_at > ? ORDER BY s.created_at DESC, s.rowid DESC`, userID, now())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Share{}
	for rows.Next() {
		var x Share
		if err := rows.Scan(&x.ID, &x.ChatID, &x.Title, &x.CreatedAt, &x.ExpiresAt); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

func (s *Store) DeleteShare(ctx context.Context, userID, id string) error {
	return oneRow(s.db.ExecContext(ctx, `DELETE FROM shares WHERE id = ? AND user_id = ?`, id, userID))
}

// SharedMessage paylaşılan sohbette görünen her şeydir.
type SharedMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

func (s *Store) ReadShare(ctx context.Context, tokenHash string) (x Share, messages []SharedMessage, err error) {
	var userID, leaf string
	err = s.db.QueryRowContext(ctx, `SELECT s.user_id, s.chat_id, s.leaf_id, c.title, s.created_at, s.expires_at FROM shares s JOIN chats c ON c.id = s.chat_id JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = ?1 AND s.expires_at > ?2 AND c.deleted_at IS NULL AND (u.expires_at = 0 OR u.expires_at > ?2)`, tokenHash, now()).
		Scan(&userID, &x.ChatID, &leaf, &x.Title, &x.CreatedAt, &x.ExpiresAt)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	if err != nil {
		return x, nil, err
	}
	path, err := s.PathTo(ctx, userID, x.ChatID, leaf)
	messages = []SharedMessage{}
	for _, m := range path {
		if m.Status != StatusRunning {
			messages = append(messages, SharedMessage{m.Role, m.Content})
		}
	}
	return x, messages, err
}

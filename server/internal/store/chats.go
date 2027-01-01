package store

import (
	"cmp"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"
)

var (
	ErrNotFound = errors.New("kayıt bulunamadı")
	ErrBusy     = errors.New("sohbette süren bir üretim var")
)

const (
	StatusRunning     = "running"
	StatusComplete    = "complete"
	StatusTruncated   = "truncated"   // uzunluk sınırında kesildi
	StatusCancelled   = "cancelled"   // kullanıcı durdurdu
	StatusInterrupted = "interrupted" // servis kapandı
	StatusWaiting     = "waiting"     // yalnızca bildirimde: kullanıcının kararı bekleniyor
	StatusFailed      = "failed"
)

type Chat struct {
	ID           string   `json:"id"`
	Title        string   `json:"title"`
	Model        string   `json:"model"`
	CreatedAt    int64    `json:"createdAt"`
	UpdatedAt    int64    `json:"updatedAt"`
	Pinned       bool     `json:"pinned"`
	FolderID     string   `json:"folderId,omitempty"`
	Tags         []string `json:"tags"`
	AssistantID  string   `json:"assistantId,omitempty"`
	CollectionID string   `json:"collectionId,omitempty"`
	ProjectID    string   `json:"projectId,omitempty"`
	MemoryOff    bool     `json:"memoryOff,omitempty"`
	DeletedAt    int64    `json:"deletedAt,omitempty"`
	activeLeafID string
}

type Message struct {
	ID        string `json:"id"`
	ParentID  string `json:"parentId,omitempty"`
	Role      string `json:"role"`
	Content   string `json:"content"`
	Status    string `json:"status"`
	ErrorCode string `json:"errorCode,omitempty"`
	RunID     string `json:"runId,omitempty"`
	Model     string `json:"model,omitempty"`
	CreatedAt int64  `json:"createdAt"`
	// Siblings aynı yerdeki seçeneklerdir (kendisi dahil), eskiden yeniye.
	Siblings []string `json:"siblings,omitempty"`
	Images   []Image  `json:"images,omitempty"`
	Files    []File   `json:"files,omitempty"`
	Sources  []Source `json:"sources,omitempty"`
	// Web soruda aramanın istendiğini, SearchQuery cevap için dışarı çıkan metni söyler.
	Web         bool       `json:"web,omitempty"`
	SearchQuery string     `json:"searchQuery,omitempty"`
	Tools       bool       `json:"tools,omitempty"` // soruda araçlar açıktı
	Skill       string     `json:"skill,omitempty"` // soruyla seçilen becerinin adı
	SkillSteps  string     `json:"-"`
	Calls       []ToolCall `json:"calls,omitempty"`
	Flagged     []Passage  `json:"flagged,omitempty"` // belgede asistana yazıldığı için modele verilmeyenler
}

// Passage bir belgenin yeriyle birlikte alınmış bölümüdür.
type Passage struct {
	Name  string `json:"name"`
	Label string `json:"label"`
	Text  string `json:"text"`
}

type Turn struct {
	User      *Message `json:"user,omitempty"`
	Assistant Message  `json:"assistant"`
	RunID     string   `json:"runId"`
	Notify    bool     `json:"-"`
	Spoken    bool     `json:"-"`
	Quiet     bool     `json:"-"`
	Ready     *Ready   `json:"-"`
}

type Run struct {
	ID, ChatID, Status, ErrorCode, Content string
}

type RunResult struct {
	Content, Status, ErrorCode string
	PromptTokens, OutputTokens int
}

func now() int64 { return time.Now().UnixMilli() }

func (s *Store) CreateChat(ctx context.Context, userID, model string) (Chat, error) {
	return s.CreateChatWith(ctx, userID, NewChat{Model: model})
}

// NewChat açılacak sohbetin seçimleridir; boş kimlik seçim yok demektir.
type NewChat struct {
	ID                                          string // istemcinin ürettiği kimlik; aynısı ikinci kez istenirse var olan sohbet döner
	Model, AssistantID, CollectionID, ProjectID string
	Title                                       string // boşsa ilk sorudan çıkar
	MemoryOff                                   bool
}

// ErrDuplicate mesajın daha önce kaydedildiğini söyler.
var ErrDuplicate = errors.New("mesaj zaten kayıtlı")

func (s *Store) CreateChatWith(ctx context.Context, userID string, n NewChat) (Chat, error) {
	if n.ID != "" {
		if c, err := s.GetChat(ctx, userID, n.ID); !errors.Is(err, ErrNotFound) {
			return c, err
		}
	}
	t := now()
	c := Chat{ID: cmp.Or(n.ID, rand.Text()), Title: makeTitle(n.Title), Model: n.Model, CreatedAt: t, UpdatedAt: t, Tags: []string{}, AssistantID: n.AssistantID, CollectionID: n.CollectionID, ProjectID: n.ProjectID, MemoryOff: n.MemoryOff}
	return c, oneRow(s.db.ExecContext(ctx, `INSERT INTO chats (id, user_id, title, model, created_at, updated_at, assistant_id, collection_id, project_id, memory_off)
		SELECT ?1, ?2, ?9, ?3, ?4, ?4, nullif(?5, ''), nullif(?6, ''), nullif(?7, ''), ?8
		WHERE (?5 = '' OR EXISTS (SELECT 1 FROM assistants WHERE id = ?5 AND user_id = ?2))
		AND (?6 = '' OR EXISTS (SELECT 1 FROM collections WHERE id = ?6 AND user_id = ?2 AND project_id IS NULL))
		AND (?7 = '' OR EXISTS (SELECT 1 FROM projects WHERE id = ?7 AND user_id = ?2))`,
		c.ID, userID, n.Model, t, n.AssistantID, n.CollectionID, n.ProjectID, n.MemoryOff, c.Title))
}

const chatColumns = `c.id, c.title, c.model, c.created_at, c.updated_at, coalesce(c.active_leaf_id, ''), c.pinned, coalesce(c.folder_id, ''),
	coalesce(c.deleted_at, 0), coalesce(c.assistant_id, ''), coalesce(c.collection_id, ''), coalesce(c.project_id, ''), c.memory_off, (SELECT coalesce(group_concat(tag, ','), '') FROM chat_tags WHERE chat_id = c.id)`

func scanChat(row interface{ Scan(...any) error }, extra ...any) (c Chat, err error) {
	var tags string
	err = row.Scan(append([]any{&c.ID, &c.Title, &c.Model, &c.CreatedAt, &c.UpdatedAt, &c.activeLeafID, &c.Pinned, &c.FolderID, &c.DeletedAt, &c.AssistantID, &c.CollectionID, &c.ProjectID, &c.MemoryOff, &tags}, extra...)...)
	c.Tags = strings.FieldsFunc(tags, func(r rune) bool { return r == ',' })
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return c, err
}

// ListChats içinde mesaj olan sohbetleri döner: önce sabitlenenler, sonra en yeniden eskiye.
func (s *Store) ListChats(ctx context.Context, userID string) ([]Chat, error) {
	return s.chats(ctx, `c.user_id = ? AND c.active_leaf_id IS NOT NULL AND c.deleted_at IS NULL ORDER BY c.pinned DESC, c.updated_at DESC, c.rowid DESC`, userID)
}

func (s *Store) ListTrash(ctx context.Context, userID string) ([]Chat, error) {
	return s.chats(ctx, `c.user_id = ? AND c.deleted_at IS NOT NULL ORDER BY c.deleted_at DESC`, userID)
}

func (s *Store) chats(ctx context.Context, where string, args ...any) ([]Chat, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+chatColumns+` FROM chats c WHERE `+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Chat{}
	for rows.Next() {
		c, err := scanChat(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

type queryer interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func getChat(ctx context.Context, q queryer, userID, id string) (Chat, error) {
	return scanChat(q.QueryRowContext(ctx, `SELECT `+chatColumns+` FROM chats c WHERE c.id = ? AND c.user_id = ?`, id, userID))
}

func (s *Store) GetChat(ctx context.Context, userID, id string) (Chat, error) {
	return getChat(ctx, s.db, userID, id)
}

// ActivePath ekranda görünen dalı, ilk mesajdan sona doğru döner.
func (s *Store) ActivePath(ctx context.Context, userID, chatID string) ([]Message, error) {
	c, err := s.GetChat(ctx, userID, chatID)
	if err != nil {
		return nil, err
	}
	return s.PathTo(ctx, userID, chatID, c.activeLeafID)
}

func (s *Store) PathTo(ctx context.Context, userID, chatID, leafID string) ([]Message, error) {
	rows, err := s.db.QueryContext(ctx, `
		WITH RECURSIVE path (id, parent_id, depth) AS (
			SELECT id, parent_id, 0 FROM messages WHERE id = ? AND chat_id = ? AND user_id = ?
			UNION ALL
			SELECT m.id, m.parent_id, depth + 1 FROM messages m JOIN path ON m.id = path.parent_id
		)
		SELECT m.id, coalesce(m.parent_id, ''), m.role, m.content, coalesce(r.status, 'complete'),
		       coalesce(r.error_code, ''), coalesce(r.id, ''), coalesce(r.model, ''), m.created_at, m.web, m.search_query,
		       (SELECT group_concat(id, ',' ORDER BY created_at, rowid) FROM messages WHERE chat_id = m.chat_id AND parent_id IS m.parent_id),
		       (SELECT coalesce(group_concat(i.id || ':' || i.width || ':' || i.height, ' ' ORDER BY mi.position), '')
		        FROM message_images mi JOIN images i ON i.id = mi.image_id WHERE mi.message_id = m.id), `+filesOf+`, `+sourcesOf+`, m.tools, m.skill, m.skill_steps, `+callsOf+`, m.flagged
		FROM path JOIN messages m ON m.id = path.id LEFT JOIN runs r ON r.message_id = m.id
		ORDER BY depth DESC`, leafID, chatID, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Message{}
	for rows.Next() {
		var m Message
		var siblings, images, files, sources, calls, flagged string
		if err := rows.Scan(&m.ID, &m.ParentID, &m.Role, &m.Content, &m.Status, &m.ErrorCode, &m.RunID, &m.Model, &m.CreatedAt, &m.Web, &m.SearchQuery, &siblings, &images, &files, &sources, &m.Tools, &m.Skill, &m.SkillSteps, &calls, &flagged); err != nil {
			return nil, err
		}
		if m.Images, err = parseImages(images); err != nil {
			return nil, err
		}
		if m.Files, err = parseFiles(files); err != nil {
			return nil, err
		}
		if sources != "[]" {
			if err := json.Unmarshal([]byte(sources), &m.Sources); err != nil {
				return nil, err
			}
		}
		if calls != "[]" {
			if err := json.Unmarshal([]byte(calls), &m.Calls); err != nil {
				return nil, err
			}
		}
		if flagged != "[]" {
			if err := json.Unmarshal([]byte(flagged), &m.Flagged); err != nil {
				return nil, err
			}
		}
		m.Siblings = strings.Split(siblings, ",")
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Store) StartTurn(ctx context.Context, userID, chatID, content, model string, images ...string) (Turn, error) {
	return s.StartTurnWith(ctx, userID, chatID, content, model, Attachments{Images: images})
}

// StartTurnWith kullanıcı mesajını, eklerini ve boş cevabı birlikte kaydeder.
func (s *Store) StartTurnWith(ctx context.Context, userID, chatID, content, model string, with Attachments) (Turn, error) {
	var turn Turn
	err := s.change(ctx, func(tx *sql.Tx) (string, error) {
		if with.ID != "" {
			var known bool
			if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM messages m JOIN chats c ON c.id = m.chat_id WHERE m.id = ? AND c.id = ? AND c.user_id = ?)`, with.ID, chatID, userID).Scan(&known); err != nil {
				return "", err
			}
			if known {
				return "", ErrDuplicate
			}
		}
		c, err := idleChat(ctx, tx, userID, chatID)
		if err != nil {
			return "", err
		}
		user := Message{ID: cmp.Or(with.ID, rand.Text()), ParentID: c.activeLeafID, Role: "user", Content: content, Status: StatusComplete, CreatedAt: now(), Web: with.Web, Tools: with.Tools, Skill: with.Skill.Name, SkillSteps: with.Skill.Steps}
		if err := insertMessage(ctx, tx, userID, chatID, user); err != nil {
			return "", err
		}
		if err := attachImages(ctx, tx, userID, user.ID, with.Images); err != nil {
			return "", err
		}
		if err := attachFiles(ctx, tx, userID, user.ID, with.Files); err != nil {
			return "", err
		}
		if c.Title == "" {
			if _, err := tx.ExecContext(ctx, `UPDATE chats SET title = ? WHERE id = ?`, makeTitle(content), chatID); err != nil {
				return "", err
			}
		}
		turn, err = startRun(ctx, tx, userID, chatID, user.ID, model)
		turn.User = &user
		return chatID, err
	})
	return turn, err
}

// StartRegenerate aynı soruya yeni bir cevap açar; eski cevap ağaçta kalır.
func (s *Store) StartRegenerate(ctx context.Context, userID, chatID, messageID, model string) (Turn, error) {
	var turn Turn
	err := s.change(ctx, func(tx *sql.Tx) (string, error) {
		if _, err := idleChat(ctx, tx, userID, chatID); err != nil {
			return "", err
		}
		var parent string
		err := tx.QueryRowContext(ctx, `SELECT parent_id FROM messages WHERE id = ? AND chat_id = ? AND role = 'assistant'`, messageID, chatID).Scan(&parent)
		if errors.Is(err, sql.ErrNoRows) {
			return "", ErrNotFound
		}
		if err != nil {
			return "", err
		}
		turn, err = startRun(ctx, tx, userID, chatID, parent, model)
		return chatID, err
	})
	return turn, err
}

func idleChat(ctx context.Context, tx *sql.Tx, userID, chatID string) (Chat, error) {
	c, err := getChat(ctx, tx, userID, chatID)
	if err != nil {
		return c, err
	}
	if c.DeletedAt != 0 {
		return c, ErrNotFound
	}
	var running int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM runs WHERE chat_id = ? AND status = 'running'`, chatID).Scan(&running); err != nil {
		return c, err
	}
	if running > 0 {
		return c, ErrBusy
	}
	return c, nil
}

func startRun(ctx context.Context, tx *sql.Tx, userID, chatID, parentID, model string) (Turn, error) {
	runID := rand.Text()
	m := Message{ID: rand.Text(), ParentID: parentID, Role: "assistant", Status: StatusRunning, RunID: runID, Model: model, CreatedAt: now()}
	if err := insertMessage(ctx, tx, userID, chatID, m); err != nil {
		return Turn{}, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO runs (id, user_id, chat_id, message_id, model, status, started_at) VALUES (?, ?, ?, ?, ?, 'running', ?)`,
		runID, userID, chatID, m.ID, model, m.CreatedAt); err != nil {
		return Turn{}, err
	}
	_, err := tx.ExecContext(ctx, `UPDATE chats SET active_leaf_id = ?, model = ?, updated_at = ? WHERE id = ?`, m.ID, model, m.CreatedAt, chatID)
	return Turn{Assistant: m, RunID: runID}, err
}

func insertMessage(ctx context.Context, tx *sql.Tx, userID, chatID string, m Message) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO messages (id, user_id, chat_id, parent_id, role, content, created_at, web, tools, skill, skill_steps) VALUES (?, ?, ?, nullif(?, ''), ?, ?, ?, ?, ?, ?, ?)`,
		m.ID, userID, chatID, m.ParentID, m.Role, m.Content, m.CreatedAt, m.Web, m.Tools, m.Skill, m.SkillSteps)
	return err
}

func (s *Store) GetRun(ctx context.Context, userID, id string) (r Run, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT r.id, r.chat_id, r.status, r.error_code, m.content
		FROM runs r JOIN messages m ON m.id = r.message_id WHERE r.id = ? AND r.user_id = ?`, id, userID).
		Scan(&r.ID, &r.ChatID, &r.Status, &r.ErrorCode, &r.Content)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return r, err
}

// SaveFlagged cevaba modele verilmeyen bölümleri ekler.
func (s *Store) SaveFlagged(ctx context.Context, messageID string, more []Passage) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		var raw string
		if err := tx.QueryRowContext(ctx, `SELECT flagged FROM messages WHERE id = ?`, messageID).Scan(&raw); err != nil {
			return err
		}
		var all []Passage
		if err := json.Unmarshal([]byte(raw), &all); err != nil {
			return err
		}
		for _, p := range more {
			if !slices.Contains(all, p) {
				all = append(all, p)
			}
		}
		out, err := json.Marshal(all)
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `UPDATE messages SET flagged = ? WHERE id = ?`, string(out), messageID)
		return err
	})
}

func (s *Store) SaveProgress(ctx context.Context, runID, content string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE messages SET content = ? WHERE id = (SELECT message_id FROM runs WHERE id = ?)`, content, runID)
	return err
}

func (s *Store) FinishRun(ctx context.Context, runID string, r RunResult) error {
	return s.change(ctx, func(tx *sql.Tx) (chatID string, err error) {
		if _, err := tx.ExecContext(ctx, `UPDATE messages SET content = ? WHERE id = (SELECT message_id FROM runs WHERE id = ?)`, r.Content, runID); err != nil {
			return "", err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE tool_calls SET status = 'cancelled', finished_at = ? WHERE status IN ('waiting', 'running') AND message_id = (SELECT message_id FROM runs WHERE id = ?)`, now(), runID); err != nil {
			return "", err
		}
		err = tx.QueryRowContext(ctx, `UPDATE runs SET status = ?, error_code = ?, prompt_tokens = ?, output_tokens = ?, finished_at = ? WHERE id = ? RETURNING chat_id`,
			r.Status, r.ErrorCode, r.PromptTokens, r.OutputTokens, now(), runID).Scan(&chatID)
		return chatID, err
	})
}

// InterruptRunning açılışta çağrılır: önceki süreçten kalan üretimler artık sürmüyordur.
func (s *Store) InterruptRunning(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `UPDATE runs SET status = 'interrupted', finished_at = ? WHERE status = 'running'`, now())
	if err == nil {
		_, err = s.db.ExecContext(ctx, `UPDATE studies SET status = 'interrupted' WHERE status = 'running'`)
	}
	if err == nil {
		_, err = s.db.ExecContext(ctx, `UPDATE pictures SET status = 'interrupted' WHERE status IN ('queued', 'running')`)
	}
	if err == nil {
		_, err = s.db.ExecContext(ctx, `UPDATE tool_calls SET status = 'cancelled', finished_at = ? WHERE status IN ('waiting', 'running')`, now())
	}
	return err
}

func makeTitle(content string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(content), "\n")
	r := []rune(strings.TrimSpace(line))
	if len(r) > 60 {
		return string(r[:59]) + "…"
	}
	return string(r)
}

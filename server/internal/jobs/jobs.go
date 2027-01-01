// Package jobs çok adımlı işleri istemciden bağımsız, yeniden açılışta sürecek biçimde yürütür (ADR-0031).
package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/engine"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/runs"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/store"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/tools"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/websearch"
)

const (
	Task     = "task"
	Research = "research"

	maxPlan  = 8
	maxTitle = 300 // karakter
	maxGoal  = 4000
)

// Kullanıcının göreve verdiği karar.
const (
	Approve  = "approve"
	Continue = "continue"
	Finish   = "finish"
	Cancel   = "cancel"
)

var (
	ErrInput = errors.New("görev bilgisi geçersiz")
	ErrState = errors.New("görev bu durumdayken yapılamaz")

	errStopped = errors.New("görev durduruldu")
	errPlan    = errors.New("model plan yazamadı")
)

type Options struct {
	Tools   runs.Toolbox
	Web     interface{ Ready(context.Context) bool }
	RetryIn time.Duration // motor kapalıyken denemeler arası
}

// New görevin girdisidir.
type New struct {
	Goal, Model, Kind       string
	ProjectID, CollectionID string
	AskPlan                 bool
	Minutes, Calls          int
	AllowWeb                bool // web araması baştan izinli; özel içerik girdiyse yine sorulur

	ScheduleID, FileID string `json:"-"`
	DueAt              int64  `json:"-"`
}

// Check görevin metnini ve sınırlarını denetler.
func Check(goal string, minutes, calls int) error {
	if strings.TrimSpace(goal) == "" || len([]rune(goal)) > maxGoal || minutes < 1 || minutes > 600 || calls < 1 || calls > 500 {
		return ErrInput
	}
	return nil
}

type Manager struct {
	store  *store.Store
	runs   *runs.Manager
	engine engine.Engine
	opts   Options

	mu     sync.Mutex
	closed bool
	active map[string]*worker
	wg     sync.WaitGroup
}

type worker struct {
	userID string
	cancel context.CancelCauseFunc
	done   chan struct{}
}

func NewManager(s *store.Store, r *runs.Manager, e engine.Engine, o Options) *Manager {
	return &Manager{store: s, runs: r, engine: e, opts: o, active: map[string]*worker{}}
}

// Resume servis kapanırken süren görevleri sürdürür.
func (m *Manager) Resume(ctx context.Context) error {
	list, err := m.store.UnfinishedJobs(ctx)
	for _, j := range list {
		m.launch(j)
	}
	return err
}

func (m *Manager) Create(ctx context.Context, userID string, in New) (store.Job, error) {
	in.Goal = strings.TrimSpace(in.Goal)
	if in.Kind == "" {
		in.Kind = Task
	}
	if err := Check(in.Goal, in.Minutes, in.Calls); err != nil || in.Kind != Task && in.Kind != Research {
		return store.Job{}, ErrInput
	}
	if in.Kind == Research {
		if m.opts.Web == nil || !m.opts.Web.Ready(ctx) {
			return store.Job{}, websearch.ErrOff
		}
		in.AskPlan = true // sorgular onaysız internete çıkmaz
	}
	chat, err := m.store.CreateChatWith(ctx, userID, store.NewChat{Model: in.Model, ProjectID: in.ProjectID, CollectionID: in.CollectionID, Title: in.Goal})
	if err != nil {
		return store.Job{}, err
	}
	if in.AllowWeb {
		for _, name := range []string{"web_search", "open_page"} {
			if err := m.store.GrantTool(ctx, chat.ID, name); err != nil {
				return store.Job{}, err
			}
		}
	}
	j, err := m.store.AddJob(ctx, store.Job{ScheduleID: in.ScheduleID, DueAt: in.DueAt, FileID: in.FileID, UserID: userID, ChatID: chat.ID, Kind: in.Kind, Goal: in.Goal, Model: in.Model, AskPlan: in.AskPlan, Status: store.JobPlanning, LimitMinutes: in.Minutes, LimitCalls: in.Calls})
	if err != nil {
		return j, err
	}
	m.launch(j)
	return j, nil
}

// Decide kullanıcının kararını uygular. steps yalnızca planı onaylarken, değiştirilmiş planı verir.
func (m *Manager) Decide(ctx context.Context, userID, id, action string, steps []string) (store.Job, error) {
	j, err := m.store.Job(ctx, userID, id)
	if err != nil {
		return j, err
	}
	next := ""
	switch waiting := j.Status == store.JobPaused || j.Status == store.JobFailed; {
	case action == Approve && j.Status == store.JobWaitingPlan:
		if steps != nil {
			if steps = tidy(steps); len(steps) == 0 {
				return j, ErrInput
			}
			if err := m.store.SetJobPlan(ctx, id, steps); err != nil {
				return j, err
			}
		}
		next = store.JobRunning
	case action == Continue && waiting:
		if j.Reason == "time" || j.Reason == "calls" {
			if err := m.store.ExtendJob(ctx, id); err != nil {
				return j, err
			}
		}
		next = phase(j)
	case action == Finish && waiting && slices.ContainsFunc(j.Steps, func(s store.JobStep) bool { return s.Status == "done" }):
		next = store.JobReporting
	case action == Cancel && j.Status != store.JobComplete && j.Status != store.JobCancelled:
		m.halt(id)
		// Durmayı beklerken bitmiş olabilir.
		if j, err = m.store.Job(ctx, userID, id); err != nil || j.Status == store.JobComplete {
			return j, err
		}
		if err := m.store.SetJob(ctx, id, store.JobCancelled, ""); err != nil {
			return j, err
		}
		return m.store.Job(ctx, userID, id)
	}
	if next == "" {
		return j, ErrState
	}
	if err := m.store.SetJob(ctx, id, next, ""); err != nil {
		return j, err
	}
	if j, err = m.store.Job(ctx, userID, id); err == nil {
		m.launch(j)
	}
	return j, err
}

// phase duran görevin nereden süreceğidir.
func phase(j store.Job) string {
	switch {
	case len(j.Steps) == 0:
		return store.JobPlanning
	case slices.ContainsFunc(j.Steps, func(s store.JobStep) bool { return s.Status != "done" }):
		return store.JobRunning
	default:
		return store.JobReporting
	}
}

func (m *Manager) halt(id string) {
	m.mu.Lock()
	w := m.active[id]
	m.mu.Unlock()
	if w != nil {
		w.cancel(errStopped)
		<-w.done
	}
}

// Active süren görev olup olmadığını söyler.
func (m *Manager) Active() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.active) > 0
}

// ActiveFor kişinin süren görevi olup olmadığını söyler.
func (m *Manager) ActiveFor(userID string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, w := range m.active {
		if w.userID == userID {
			return true
		}
	}
	return false
}

// Shutdown görevleri bırakır; durumları kayıtlı olduğundan sonraki açılışta sürerler.
func (m *Manager) Shutdown() {
	m.mu.Lock()
	m.closed = true
	for _, w := range m.active {
		w.cancel(runs.ErrClosed)
	}
	m.mu.Unlock()
	m.wg.Wait()
}

func (m *Manager) launch(j store.Job) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed || m.active[j.ID] != nil {
		return
	}
	ctx, cancel := context.WithCancelCause(context.Background())
	w := &worker{userID: j.UserID, cancel: cancel, done: make(chan struct{})}
	m.active[j.ID] = w
	m.wg.Go(func() {
		m.work(ctx, j.UserID, j.ID)
		cancel(nil)
		m.mu.Lock()
		delete(m.active, j.ID)
		m.mu.Unlock()
		close(w.done)
		m.store.Wake() // "süren iş yok" bekleyen telefon görsün
	})
}

// work görevi bitene, durana ya da kullanıcıya soru çıkana kadar yürütür.
func (m *Manager) work(ctx context.Context, userID, id string) {
	attempts := 0
	for {
		j, err := m.store.Job(ctx, userID, id)
		if err == nil {
			switch j.Status {
			case store.JobPlanning:
				err = m.plan(ctx, j)
			case store.JobRunning:
				err = m.next(ctx, j)
			case store.JobReporting:
				err = m.report(ctx, j)
			default:
				return
			}
		}
		switch {
		case err == nil:
			attempts = 0
			continue
		case ctx.Err() != nil:
			return
		case errors.Is(err, errUserStopped):
			err = m.store.SetJob(ctx, id, store.JobPaused, "stopped")
		case errors.Is(err, store.ErrNotFound): // sohbet silindi ya da çöpte
			err = m.store.SetJob(ctx, id, store.JobCancelled, "")
		case errors.Is(err, engine.ErrUnavailable) && attempts < 5: // açılışta motor henüz kalkmamış olabilir
			attempts++
			if !sleep(ctx, m.opts.RetryIn) {
				return
			}
			continue
		default:
			slog.Error("görev durdu", "görev", id, "hata", err)
			code := runs.ErrorCode(err)
			if errors.Is(err, errPlan) {
				code = "plan_failed"
			}
			err = m.store.SetJob(ctx, id, store.JobFailed, code)
			m.notify(ctx, j, "Görev bitmeden durdu.", store.StatusFailed)
		}
		if err != nil {
			slog.Error("görev durumu kaydedilemedi", "görev", id, "hata", err)
		}
		return
	}
}

func sleep(ctx context.Context, d time.Duration) bool {
	select {
	case <-time.After(d):
		return true
	case <-ctx.Done():
		return false
	}
}

func (m *Manager) notify(ctx context.Context, j store.Job, body, status string) {
	if j.Late() {
		body = "Bilgisayar kapalı ya da uykuda olduğu için geç başladı. Zamanı: " + time.UnixMilli(j.DueAt).Format("02.01.2006 15:04") + ". " + body
	}
	if err := m.store.AddNotification(ctx, j.UserID, j.ChatID, body, status, j.Model); err != nil {
		slog.Error("bildirim kaydedilemedi", "görev", j.ID, "hata", err)
	}
}

const planPrompt = "Kullanıcının görevini, sırayla yapılacak en az 2, en çok 6 küçük adıma böl. Her adım tek cümle olsun, kendi başına yapılabilsin ve sonucu görülebilsin. " +
	"Son cevabı yazmak ayrıca yapılacak; onu adım olarak ekleme. Yalnızca elindeki araçlarla yapılabilecek adımlar yaz. " +
	"Adımlar Türkçe birer cümledir; araç adı, işlev çağrısı ya da kod yazma. Kullanıcı kendi notlarından ya da dosyalarından söz ediyorsa internete değil onlara bak."

var planFormat = json.RawMessage(`{"type":"object","properties":{"steps":{"type":"array","items":{"type":"string"},"minItems":1,"maxItems":8}},"required":["steps"]}`)

func (m *Manager) plan(ctx context.Context, j store.Job) error {
	system := planPrompt
	if j.Kind == Research {
		system = researchPlan
	} else if m.canUseTools(ctx, j.Model) {
		list, err := m.opts.Tools.Available(ctx, tools.Call{UserID: j.UserID, ChatID: j.ChatID})
		if err != nil {
			return err
		}
		system += "\nAraçların yapabildikleri:" // adları verilmez; yoksa adım yerine çağrı yazan model oluyor
		for _, t := range list {
			line, _, _ := strings.Cut(t.Description, "\n")
			system += "\n- " + clip(line, 200)
		}
	} else {
		system += " Hiç araç yok; adımlar yalnızca düşünerek ve yazarak yapılacak."
	}
	var out struct{ Steps []string }
	if err := m.ask(ctx, j, system, j.Goal, planFormat, 800, &out); err != nil {
		return err
	}
	steps := tidy(out.Steps)
	if len(steps) == 0 {
		return errPlan
	}
	if err := m.store.SetJobPlan(ctx, j.ID, steps); err != nil {
		return err
	}
	if j.AskPlan {
		if err := m.store.SetJob(ctx, j.ID, store.JobWaitingPlan, ""); err != nil {
			return err
		}
		m.notify(ctx, j, "Plan hazır, onayını bekliyor.", store.StatusWaiting)
		return nil
	}
	return m.store.SetJob(ctx, j.ID, store.JobRunning, "")
}

func tidy(steps []string) (out []string) {
	for _, s := range steps {
		if s = clip(strings.Join(strings.Fields(s), " "), maxTitle); s != "" && len(out) < maxPlan {
			out = append(out, s)
		}
	}
	return out
}

// ask sohbete yazılmayan kısa bir soruyu JSON cevabıyla sorar.
func (m *Manager) ask(ctx context.Context, j store.Job, system, question string, format json.RawMessage, tokens int, out any) error {
	started := time.Now()
	var text strings.Builder
	zero := 0.0
	err := m.runs.Exclusive(ctx, func() error {
		_, err := m.engine.Chat(ctx, engine.ChatRequest{Model: j.Model, ContextTokens: m.runs.ContextTokens(j.Model), MaxTokens: tokens, Temperature: &zero, Format: format,
			Messages: []engine.Message{{Role: "system", Content: system}, {Role: "user", Content: question}}}, func(s string) { text.WriteString(s) })
		return err
	})
	if err != nil {
		return err
	}
	if err := json.Unmarshal([]byte(text.String()), out); err != nil {
		return fmt.Errorf("%w: %v", errPlan, err)
	}
	return m.store.SpendJob(ctx, j.ID, time.Since(started).Milliseconds())
}

func (m *Manager) canUseTools(ctx context.Context, model string) bool {
	models, err := m.engine.Models(ctx)
	return err == nil && m.opts.Tools != nil && slices.ContainsFunc(models, func(x engine.Model) bool { return x.Name == model && x.Tools })
}

// next sıradaki adımı yapar; sınır dolduysa kullanıcıya sorar.
func (m *Manager) next(ctx context.Context, j store.Job) error {
	at := slices.IndexFunc(j.Steps, func(s store.JobStep) bool { return s.Status != "done" })
	if at < 0 {
		return m.store.SetJob(ctx, j.ID, store.JobReporting, "")
	}
	reason := ""
	if j.SpentMs >= int64(j.LimitMinutes)*60_000 {
		reason = "time"
	} else if j.Calls >= j.LimitCalls {
		reason = "calls"
	}
	if reason != "" {
		if err := m.store.SetJob(ctx, j.ID, store.JobPaused, reason); err != nil {
			return err
		}
		m.notify(ctx, j, "Görev sınırına geldi. Sürsün mü?", store.StatusWaiting)
		return nil
	}
	var plan strings.Builder
	for _, s := range j.Steps {
		fmt.Fprintf(&plan, "%d. %s\n", s.N, s.Title)
	}
	step := j.Steps[at]
	question := fmt.Sprintf("Görev: %s\n\nPlan:\n%s\nŞimdi yalnızca %d. adımı yap: %s\nBulduğunu kısaca yaz, sonraki adımlara geçme.", j.Goal, plan.String(), step.N, step.Title)
	with := store.Attachments{Tools: m.canUseTools(ctx, j.Model), Quiet: true}
	if j.Kind == Research {
		with = store.Attachments{Quiet: true, Ready: &store.Ready{Query: step.Title}}
		question = step.Title + "\n\nBu, şu araştırmanın bir parçası: " + j.Goal
	}
	if j.FileID != "" {
		with.Files = []string{j.FileID}
	}
	step.Status = "running"
	if _, err := m.answer(ctx, j, step.MessageID, question, with, func(messageID string) error {
		step.MessageID = messageID
		return m.store.SetJobStep(ctx, j.ID, step)
	}); err != nil {
		return err
	}
	step.Status = "done"
	return m.store.SetJobStep(ctx, j.ID, step)
}

// answer soruyu sohbette sorar ve cevabın bitmesini bekler. before doluysa önceki denemenin cevabıdır.
func (m *Manager) answer(ctx context.Context, j store.Job, before, question string, with store.Attachments, onStart func(messageID string) error) (store.Run, error) {
	var turn store.Turn
	if before != "" {
		old, err := m.store.MessageRun(ctx, j.UserID, before)
		if err != nil {
			return old, err
		}
		if old.Status == store.StatusComplete || old.Status == store.StatusTruncated {
			return old, nil // servis, sonucu kaydettikten hemen sonra kapanmış
		}
	}
	for {
		var err error
		if before != "" {
			turn, err = m.runs.Redo(ctx, j.UserID, j.ChatID, before, j.Model, with.Ready)
		} else {
			turn, err = m.runs.SendWith(ctx, j.UserID, j.ChatID, question, j.Model, with)
		}
		if errors.Is(err, store.ErrBusy) { // kullanıcı araya soru yazmış
			if !sleep(ctx, time.Second) {
				return store.Run{}, ctx.Err()
			}
			continue
		}
		if err != nil {
			return store.Run{}, err
		}
		break
	}
	if err := onStart(turn.Assistant.ID); err != nil {
		m.stop(turn.RunID)
		return store.Run{}, err
	}
	spent := m.wait(ctx, turn.RunID)
	if ctx.Err() != nil {
		return store.Run{}, ctx.Err()
	}
	if err := m.store.SpendJob(ctx, j.ID, spent.Milliseconds()); err != nil {
		return store.Run{}, err
	}
	run, err := m.store.GetRun(ctx, j.UserID, turn.RunID)
	if err != nil {
		return run, err
	}
	switch run.Status {
	case store.StatusComplete, store.StatusTruncated:
		return run, nil
	case store.StatusCancelled:
		return run, errUserStopped
	case store.StatusFailed:
		return run, codeError(run.ErrorCode)
	default:
		return run, runs.ErrClosed
	}
}

var errUserStopped = errors.New("kullanıcı adımı durdurdu")

// codeError sohbetteki hatayı göreve taşır.
type codeError string

func (e codeError) Error() string { return string(e) }

func (e codeError) Is(target error) bool {
	return e == "engine_unavailable" && target == engine.ErrUnavailable
}

// wait cevap bitene kadar bekler ve izin beklenen süre dışında geçen zamanı verir.
func (m *Manager) wait(ctx context.Context, runID string) (spent time.Duration) {
	const beat = time.Second
	tick := time.NewTicker(beat)
	defer tick.Stop()
	for {
		sub, ok := m.runs.Subscribe(runID)
		if !ok {
			return spent
		}
		for open := true; open; {
			select {
			case _, open = <-sub.Events:
			case <-tick.C:
				if !m.runs.Waiting(runID) {
					spent += beat
				}
			case <-ctx.Done():
				sub.Close()
				if !errors.Is(context.Cause(ctx), runs.ErrClosed) {
					m.stop(runID)
				}
				return spent
			}
		}
		sub.Close()
	}
}

// stop cevabı keser ve gerçekten durmasını bekler; iptal edilen görev arkada üretim bırakmaz.
func (m *Manager) stop(runID string) {
	m.runs.Cancel(runID)
	for {
		sub, ok := m.runs.Subscribe(runID)
		if !ok {
			return
		}
		for range sub.Events { // bitince kapanır
		}
		sub.Close()
	}
}

func clip(text string, n int) string {
	if r := []rune(text); len(r) > n {
		return string(r[:n]) + "…"
	}
	return text
}

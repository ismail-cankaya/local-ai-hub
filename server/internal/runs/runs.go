// Package runs üretimleri istemci bağlantısından bağımsız yürütür (ADR-0005).
package runs

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/engine"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/store"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/tools"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/websearch"
)

var (
	ErrEmpty    = errors.New("mesaj boş")
	ErrTooLong  = errors.New("mesaj bağlama sığmıyor")
	ErrNoVision = errors.New("görsel okuyan model yok")
	ErrClosed   = errors.New("servis kapanıyor")

	errCancelled = errors.New("kullanıcı durdurdu")
)

type Options struct {
	ContextTokens int
	FlushEvery    time.Duration
	Search        Searcher      // nil: bilgi havuzu yok
	Web           Web           // nil: web araması yok
	Tools         Toolbox       // nil: araç yok
	AskAfter      time.Duration // izin bu kadar beklerse haber verilir; sıfır: hiç
	NotifyAfter   time.Duration // bundan uzun süren iş bildirim bırakır; sıfır: hiçbiri
}

type Event struct {
	Text      string
	Queued    bool // yalnızca Text boş ve Done değilken anlamlı
	Reading   Reading
	Sources   []store.Source
	Query     string // internete giden sorgu
	Calls     []store.ToolCall
	Done      bool
	Status    string
	ErrorCode string
}

// Reading uzun belgenin kaçıncı parçasının okunduğudur; Total sıfırsa okuma yoktur.
type Reading struct {
	Done  int `json:"done"`
	Total int `json:"total"`
}

type Manager struct {
	store  *store.Store
	engine engine.Engine
	opts   Options

	mu     sync.Mutex
	closed bool
	active map[string]*live
	wg     sync.WaitGroup
	others int             // sohbet dışı işler (sınama)
	base   context.Context // sohbet dışı işler servis kapanınca bununla kesilir
	stop   context.CancelFunc
	gpu    chan struct{} // tek yer: aynı anda tek üretim (ADR-0008)
}

type live struct {
	userID  string
	cancel  context.CancelCauseFunc
	text    strings.Builder
	queued  bool
	reading Reading
	sources []store.Source
	query   string
	calls   []store.ToolCall
	pending *pending
	subs    map[chan Event]struct{}
}

func New(s *store.Store, e engine.Engine, o Options) *Manager {
	base, stop := context.WithCancel(context.Background())
	return &Manager{store: s, engine: e, opts: o, active: map[string]*live{}, base: base, stop: stop, gpu: make(chan struct{}, 1)}
}

func (m *Manager) Send(ctx context.Context, userID, chatID, content, model string, images ...string) (store.Turn, error) {
	return m.SendWith(ctx, userID, chatID, content, model, store.Attachments{Images: images})
}

func (m *Manager) SendWith(ctx context.Context, userID, chatID, content, model string, with store.Attachments) (store.Turn, error) {
	if with.Web && (m.opts.Web == nil || len(links(content)) == 0 && !m.opts.Web.Ready(ctx)) {
		return store.Turn{}, websearch.ErrOff
	}
	if with.Skill.ID != "" {
		k, err := m.store.Skill(ctx, userID, with.Skill.ID)
		if err != nil {
			return store.Turn{}, err
		}
		with.Skill = k
	}
	return m.ask(ctx, userID, chatID, content, model, with.Skill.Steps, len(with.Images) > 0, func(content, model string) (store.Turn, error) {
		turn, err := m.store.StartTurnWith(ctx, userID, chatID, content, model, with)
		turn.Notify, turn.Spoken, turn.Quiet, turn.Ready = with.Notify, with.Spoken, with.Quiet, with.Ready
		return turn, err
	})
}

// Edit sorunun yeni yazımıyla ayrı bir dal açar.
func (m *Manager) Edit(ctx context.Context, userID, chatID, messageID, content, model string) (store.Turn, error) {
	return m.ask(ctx, userID, chatID, content, model, "", false, func(content, model string) (store.Turn, error) {
		return m.store.StartEdit(ctx, userID, chatID, messageID, content, model)
	})
}

func (m *Manager) ask(ctx context.Context, userID, chatID, content, model, steps string, withImage bool, start func(content, model string) (store.Turn, error)) (store.Turn, error) {
	content = strings.TrimSpace(content)
	if content == "" {
		return store.Turn{}, ErrEmpty
	}
	instructions, err := m.store.Instructions(ctx, userID, chatID)
	if err != nil {
		return store.Turn{}, err
	}
	if model, err = m.route(ctx, userID, chatID, model, withImage); err != nil {
		return store.Turn{}, err
	}
	if !fits(content, instructions+skillText("", steps), m.ContextTokens(model)) {
		return store.Turn{}, ErrTooLong
	}
	if err := m.remember(ctx, userID, chatID, content); err != nil {
		return store.Turn{}, err
	}
	return m.begin(userID, chatID, model, func() (store.Turn, error) { return start(content, model) })
}

func (m *Manager) Regenerate(ctx context.Context, userID, chatID, messageID, model string) (store.Turn, error) {
	model, err := m.route(ctx, userID, chatID, model, false)
	if err != nil {
		return store.Turn{}, err
	}
	return m.begin(userID, chatID, model, func() (store.Turn, error) {
		return m.store.StartRegenerate(ctx, userID, chatID, messageID, model)
	})
}

// Redo görevin yarım kalan adımını, bitince haber vermeden yeniden üretir.
func (m *Manager) Redo(ctx context.Context, userID, chatID, messageID, model string, ready *store.Ready) (store.Turn, error) {
	return m.begin(userID, chatID, model, func() (store.Turn, error) {
		turn, err := m.store.StartRegenerate(ctx, userID, chatID, messageID, model)
		turn.Quiet, turn.Ready = true, ready
		return turn, err
	})
}

// route sohbette görsel varsa ve seçili model göremiyorsa kurulu ilk gören modeli seçer (ADR-0014).
func (m *Manager) route(ctx context.Context, userID, chatID, model string, withImage bool) (string, error) {
	if !withImage {
		path, err := m.store.ActivePath(ctx, userID, chatID)
		if err != nil {
			return "", err
		}
		withImage = slices.ContainsFunc(path, func(m store.Message) bool { return len(m.Images) > 0 })
	}
	if !withImage {
		return model, nil
	}
	user, err := m.store.User(ctx, userID)
	if err != nil {
		return "", err
	}
	models, err := m.engine.Models(ctx)
	if err != nil {
		return model, nil // motor kapalıysa üretim kendi hatasını verir
	}
	other := ""
	for _, x := range models {
		if x.Vision && x.Name == model {
			return model, nil
		}
		if x.Vision && other == "" && user.MayUse(x.Name) {
			other = x.Name
		}
	}
	if other == "" {
		return "", ErrNoVision
	}
	return other, nil
}

// begin üretimi başlatan tek yerdir; kişinin izni ve sınırı burada denetlenir.
func (m *Manager) begin(userID, chatID, model string, start func() (store.Turn, error)) (store.Turn, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return store.Turn{}, ErrClosed
	}
	if err := m.store.Allow(context.Background(), userID, model); err != nil {
		return store.Turn{}, err
	}
	turn, err := start()
	if err != nil {
		return turn, err
	}
	if err := m.store.Count(context.Background(), userID); err != nil {
		slog.Error("günlük sayım yazılamadı", "hata", err)
	}
	ctx, cancel := context.WithCancelCause(context.Background())
	m.active[turn.RunID] = &live{userID: userID, cancel: cancel, subs: map[chan Event]struct{}{}}
	m.wg.Add(1)
	go m.run(ctx, userID, chatID, turn)
	return turn, nil
}

func (m *Manager) run(ctx context.Context, userID, chatID string, turn store.Turn) {
	defer m.wg.Done()
	started := time.Now()
	result, err := m.generate(ctx, userID, chatID, turn)

	out := store.RunResult{Status: store.StatusComplete, PromptTokens: result.PromptTokens, OutputTokens: result.OutputTokens}
	switch cause := context.Cause(ctx); {
	case err == nil && result.Truncated:
		out.Status = store.StatusTruncated
	case err == nil:
	case errors.Is(cause, errCancelled):
		out.Status = store.StatusCancelled
	case errors.Is(cause, ErrClosed):
		out.Status = store.StatusInterrupted
	default:
		out.Status, out.ErrorCode = store.StatusFailed, ErrorCode(err)
		slog.Error("üretim başarısız", "çalışma", turn.RunID, "hata", err)
	}

	m.mu.Lock()
	out.Content = m.active[turn.RunID].text.String()
	m.mu.Unlock()
	// Önce kayıt, sonra haber: "bitti" gören istemci sohbeti okuyunca tam metni bulur.
	if err := m.store.FinishRun(context.Background(), turn.RunID, out); err != nil {
		slog.Error("sonuç kaydedilemedi", "çalışma", turn.RunID, "hata", err)
	}
	// İş süren işlerden çıkmadan önce: "süren iş yok" gören telefon haberi de almış olur.
	silent := out.Status == store.StatusCancelled || out.Status == store.StatusInterrupted
	if long := m.opts.NotifyAfter > 0 && time.Since(started) >= m.opts.NotifyAfter; !silent && !turn.Quiet && (long || turn.Notify) {
		if err := m.store.AddNotification(m.base, userID, chatID, out.Content, out.Status, turn.Assistant.Model); err != nil {
			slog.Error("bildirim kaydedilemedi", "çalışma", turn.RunID, "hata", err)
		}
	}
	m.mu.Lock()
	l := m.active[turn.RunID]
	delete(m.active, turn.RunID)
	l.publish(Event{Done: true, Status: out.Status, ErrorCode: out.ErrorCode})
	for ch := range l.subs {
		close(ch)
	}
	l.subs = nil
	m.mu.Unlock()
	l.cancel(nil)
	m.store.Wake()
	if out.Status == store.StatusComplete && !turn.Quiet {
		m.suggest(m.base, userID, chatID, turn)
	}
}

// spokenStyle sesli sohbette cevabın dinlenebilir olmasını ister.
const spokenStyle = "Kullanıcı seninle sesli konuşuyor ve cevabın yüksek sesle okunacak. Kısa ve konuşur gibi cevap ver. Liste, tablo, başlık, kod ve biçim işareti kullanma."

func (m *Manager) generate(ctx context.Context, userID, chatID string, turn store.Turn) (engine.Result, error) {
	gpu := &slot{m: m, runID: turn.RunID}
	if err := gpu.take(ctx); err != nil {
		return engine.Result{}, err
	}
	defer gpu.free()
	path, err := m.store.PathTo(ctx, userID, chatID, turn.Assistant.ParentID)
	if err != nil {
		return engine.Result{}, err
	}
	if turn.Ready != nil {
		path = path[len(path)-1:]
	}
	instructions, err := m.store.Instructions(ctx, userID, chatID)
	if err != nil {
		return engine.Result{}, err
	}
	if last := path[len(path)-1]; last.SkillSteps != "" {
		instructions = strings.TrimSpace(instructions + "\n\n" + skillText(last.Skill, last.SkillSteps))
	}
	if turn.Spoken {
		instructions = strings.TrimSpace(instructions + "\n" + spokenStyle)
	}
	size := m.ContextTokens(turn.Assistant.Model)
	limit := size
	loop := toolLoop{Manager: m, size: size, userID: userID, chatID: chatID, turn: turn, slot: gpu, private: privateOrigins(path), question: path[len(path)-1].Content}
	var specs []engine.ToolSpec
	var cost int
	useTools := path[len(path)-1].Tools
	if useTools {
		if loop.list, specs, cost, err = m.toolsFor(ctx, turn.Assistant.Model, tools.Call{UserID: userID, ChatID: chatID}); err != nil {
			return engine.Result{}, err
		}
		instructions = strings.TrimSpace(instructions + "\n" + toolRules)
		for _, t := range loop.list {
			instructions = strings.TrimSpace(instructions + "\n" + t.Rules)
		}
		// Araçlara yer ayrılır; soru sığmayacaksa araç payından kısılır.
		need := EstimateTokens(systemText(instructions)) + messageTokens(path[len(path)-1]) + replyReserve
		limit = min(limit-cost, max(limit-cost-toolRoom, need))
	}
	stopFlush := m.flushLoop(turn.RunID)
	defer stopFlush()
	remembered := ""
	if !turn.Quiet {
		if remembered, err = m.memoryNote(ctx, userID, chatID, path[len(path)-1].Content); err != nil {
			return engine.Result{}, err
		}
	}
	if remembered != "" {
		m.write(turn.RunID, remembered)
	}
	block, answered, err := m.gather(ctx, userID, chatID, turn, path, instructions, limit)
	if err != nil || answered {
		return engine.Result{}, err
	}
	if last := &path[len(path)-1]; block != "" {
		last.Content = block + "\nSoru: " + last.Content
	}
	messages, maxTokens := buildContext(path, instructions, limit, func(img store.Image) []byte {
		_, data, readErr := m.store.ReadImage(ctx, userID, img.ID)
		err = errors.Join(err, readErr)
		return data
	})
	if err != nil {
		return engine.Result{}, err
	}

	req := engine.ChatRequest{Model: turn.Assistant.Model, Messages: messages, ContextTokens: size, MaxTokens: maxTokens, Tools: specs}
	if useTools {
		found := m.found(turn.RunID)
		loop.sources = len(found)
		if slices.ContainsFunc(found, func(s store.Source) bool { return s.FileID != "" }) {
			loop.private[""] = true
		}
		return loop.converse(ctx, req, cost+limit-maxTokens)
	}
	return m.engine.Chat(ctx, req, func(text string) { m.write(turn.RunID, text) })
}

// gather sorunun önüne konacak dosya ve kaynak metnini toplar. answered, modele gerek kalmadığını söyler.
func (m *Manager) gather(ctx context.Context, userID, chatID string, turn store.Turn, path []store.Message, instructions string, limit int) (block string, answered bool, err error) {
	if r := turn.Ready; r != nil && r.Query == "" {
		if len(r.Sources) > 0 {
			err = m.store.SaveSources(ctx, turn.Assistant.ID, r.Sources)
			m.setState(turn.RunID, func(l *live) { l.sources = r.Sources })
		}
		return r.Block, false, err
	}
	budget := limit - replyReserve - EstimateTokens(systemText(instructions)) - messageTokens(path[len(path)-1]) - 16
	tools := path[len(path)-1].Tools // araçlar açıkken bulunamayanı model kendisi arar
	question := path[len(path)-1].Content
	var attached []store.Source
	for _, msg := range path {
		for _, f := range msg.Files {
			attached = append(attached, store.Source{FileID: f.ID, Name: f.Name})
		}
	}
	var guard screen
	figures, counted, err := m.withFigures(ctx, attached, question, 1, budget/3, &guard)
	if err != nil {
		return "", false, err
	}
	budget -= EstimateTokens(figures)
	fromFiles, note, err := m.withFiles(ctx, userID, turn.RunID, turn.Assistant.Model, path, budget*2/3, &guard)
	if err != nil {
		return "", false, err
	}
	budget -= EstimateTokens(fromFiles)
	web := (path[len(path)-1].Web || turn.Ready != nil) && m.opts.Web != nil
	poolBudget := budget
	if web {
		poolBudget = budget / 3 // sayfalara yer kalsın
	}
	fromPool, sources, strict, err := m.withSources(ctx, userID, chatID, path, len(counted)+1, poolBudget, &guard)
	if err != nil {
		return "", false, err
	}
	poolFigures, fromTables, err := m.withFigures(ctx, sources, question, len(counted)+len(sources)+1, (budget-EstimateTokens(fromPool))/2, &guard)
	if err != nil {
		return "", false, err
	}
	if len(sources) > 0 {
		fromPool += poolFigures
		sources = append(sources, fromTables...)
	}
	if web {
		fromWeb, pages, err := m.withWeb(ctx, turn, path, len(counted)+len(sources)+1, budget-EstimateTokens(fromPool), &guard)
		if err != nil {
			return "", false, err
		}
		if len(pages) == 0 && len(sources) == 0 && fromFiles == "" && !tools {
			m.write(turn.RunID, noPages)
			return "", true, nil
		}
		fromPool += fromWeb
		sources = append(sources, pages...)
	}
	if strict && len(sources) == 0 && fromFiles == "" && !tools {
		m.write(turn.RunID, nothingFound)
		return "", true, nil
	}
	if sources = append(counted, sources...); len(sources) > 0 {
		if err := m.store.SaveSources(ctx, turn.Assistant.ID, sources); err != nil {
			return "", false, err
		}
		m.setState(turn.RunID, func(l *live) { l.sources = sources })
	}
	if len(guard.found) > 0 {
		if err := m.store.SaveFlagged(ctx, turn.Assistant.ID, guard.found); err != nil {
			return "", false, err
		}
	}
	if note != "" {
		m.write(turn.RunID, note)
	}
	return figures + fromFiles + fromPool, false, nil
}

// found cevaba şimdiye kadar bağlanan kaynaklardır.
func (m *Manager) found(runID string) []store.Source {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.active[runID].sources
}

// setState metin dışındaki durumu değiştirir ve izleyenlere tamamını bildirir.
func (m *Manager) setState(runID string, change func(*live)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	l := m.active[runID]
	change(l)
	l.publish(Event{Queued: l.queued, Reading: l.reading, Sources: l.sources, Query: l.query, Calls: l.calls})
}

func (m *Manager) write(runID, text string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	l := m.active[runID]
	l.text.WriteString(text)
	l.publish(Event{Text: text})
}

func (m *Manager) setReading(runID string, done, total int) {
	m.setState(runID, func(l *live) { l.reading = Reading{done, total} })
}

// acquire ekran kartı sırasını bekler; beklemek gerekirse izleyenlere bildirir.
func (m *Manager) acquire(ctx context.Context, runID string) (release func(), err error) {
	release = func() { <-m.gpu }
	select {
	case m.gpu <- struct{}{}:
		return release, nil
	default:
	}
	m.setQueued(runID, true)
	select {
	case m.gpu <- struct{}{}:
		m.setQueued(runID, false)
		return release, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (m *Manager) setQueued(runID string, queued bool) {
	m.setState(runID, func(l *live) { l.queued = queued })
}

// Waiting cevabın kullanıcıdan izin beklediğini söyler.
func (m *Manager) Waiting(runID string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	l := m.active[runID]
	return l != nil && l.pending != nil
}

// ActiveFor kişinin süren cevabı olup olmadığını söyler.
func (m *Manager) ActiveFor(userID string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, l := range m.active {
		if l.userID == userID {
			return true
		}
	}
	return false
}

// Active süren sohbet cevabı olup olmadığını söyler.
func (m *Manager) Active() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.active) > 0
}

// Busy süren ya da sırada bekleyen üretim olup olmadığını söyler.
func (m *Manager) Busy() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.active)+m.others > 0
}

// Exclusive sohbet dışındaki bir işi ekran kartı sırasına sokar.
func (m *Manager) Exclusive(ctx context.Context, fn func() error) error {
	m.count(1)
	defer m.count(-1)
	select {
	case m.gpu <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	}
	defer func() { <-m.gpu }()
	return fn()
}

func (m *Manager) count(n int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.others += n
}

// ContextTokens modelin bağlam uzunluğudur: kullanıcının seçtiği ya da varsayılan (ADR-0049).
// Aynı modele giden her istek bunu kullanır; yoksa motor modeli her değişimde yeniden yüklerdi.
func (m *Manager) ContextTokens(model string) int {
	n, err := m.store.ContextTokens(context.Background(), model)
	if err != nil {
		slog.Error("bağlam ayarı okunamadı", "model", model, "hata", err)
	}
	return cmp.Or(n, m.opts.ContextTokens)
}

// DefaultContext ayar yapılmamış modelin bağlam uzunluğudur.
func (m *Manager) DefaultContext() int { return m.opts.ContextTokens }

// flushLoop yarım metni aralıklarla kaydeder; dönen fonksiyon son yazmanın bitmesini bekler.
func (m *Manager) flushLoop(runID string) (stop func()) {
	quit, finished := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(finished)
		tick := time.NewTicker(m.opts.FlushEvery)
		defer tick.Stop()
		saved := 0
		for {
			select {
			case <-quit:
				return
			case <-tick.C:
				m.mu.Lock()
				text := m.active[runID].text.String()
				m.mu.Unlock()
				if len(text) == saved {
					continue
				}
				if err := m.store.SaveProgress(context.Background(), runID, text); err != nil {
					slog.Error("ara kayıt yapılamadı", "çalışma", runID, "hata", err)
					continue
				}
				saved = len(text)
			}
		}
	}()
	return func() { close(quit); <-finished }
}

// publish kilit altında çağrılır. Yetişemeyen istemcinin kanalı kapanır;
// yeniden bağlanınca metnin tamamını alır.
func (l *live) publish(ev Event) {
	for ch := range l.subs {
		select {
		case ch <- ev:
		default:
			delete(l.subs, ch)
			close(ch)
		}
	}
}

type Subscription struct {
	Snapshot string
	Queued   bool
	Reading  Reading
	Sources  []store.Source
	Query    string
	Calls    []store.ToolCall
	Events   <-chan Event
	Close    func()
}

// Subscribe o ana kadarki metni ve sonrasını verir. Üretim bitmişse false döner.
func (m *Manager) Subscribe(runID string) (*Subscription, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	l, ok := m.active[runID]
	if !ok {
		return nil, false
	}
	ch := make(chan Event, 256)
	l.subs[ch] = struct{}{}
	return &Subscription{Snapshot: l.text.String(), Queued: l.queued, Reading: l.reading, Sources: l.sources, Query: l.query, Calls: l.calls, Events: ch, Close: func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		if _, ok := l.subs[ch]; ok {
			delete(l.subs, ch)
			close(ch)
		}
	}}, true
}

func (m *Manager) Cancel(runID string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	l, ok := m.active[runID]
	if ok {
		l.cancel(errCancelled)
	}
	return ok
}

// Shutdown süren üretimleri keser, yarım metinlerin kaydedilmesini bekler.
func (m *Manager) Shutdown() {
	m.mu.Lock()
	m.closed = true
	m.stop()
	for _, l := range m.active {
		l.cancel(ErrClosed)
	}
	m.mu.Unlock()
	m.wg.Wait()
}

// ErrorCode motor hatasını arayüzün dil dosyasındaki koda çevirir.
func ErrorCode(err error) string {
	switch {
	case errors.Is(err, store.ErrExpired):
		return "access_expired"
	case errors.Is(err, store.ErrModel):
		return "model_not_allowed"
	case errors.Is(err, store.ErrDailyLimit):
		return "daily_limit"
	case errors.Is(err, engine.ErrUnavailable):
		return "engine_unavailable"
	case errors.Is(err, ErrNoTools):
		return "tools_unsupported"
	case errors.Is(err, ErrToolsTooBig):
		return "tools_too_big"
	case errors.Is(err, engine.ErrOutdated):
		return "engine_outdated"
	case errors.Is(err, engine.ErrModelNotFound):
		return "model_not_found"
	case errors.Is(err, websearch.ErrOff):
		return "web_search_off"
	case errors.Is(err, websearch.ErrKey):
		return "web_search_key"
	case errors.Is(err, websearch.ErrFailed):
		return "web_search_failed"
	default:
		return "engine_error"
	}
}

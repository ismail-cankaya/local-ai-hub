// Package evals modelleri aynı sorularla dener ve Türkçe sınama setini puanlar (ADR-0009).
package evals

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"log/slog"
	"regexp"
	"strings"
	"sync"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/engine"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/runs"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/store"
)

//go:embed turkish.json
var turkish []byte

//go:embed tools.json
var toolSet []byte

var (
	ErrBusy  = errors.New("süren bir deneme var")
	ErrInput = errors.New("soru ya da model eksik")
)

const answerTokens = 1024

type Question struct {
	ID     string `json:"id"`
	Topic  string `json:"topic"`
	Prompt string `json:"prompt"`
	Expect string `json:"expect"`
	Reject string `json:"reject"`
	// Tool araç sınamasında beklenen araçtır; boşsa hiç araç çağrılmamalıdır.
	Tool string            `json:"tool"`
	Args map[string]string `json:"args"` // girdinin uyması gereken düzenli ifadeler
}

func (q Question) passes(answer string) bool {
	return regexp.MustCompile(q.Expect).MatchString(answer) &&
		(q.Reject == "" || !regexp.MustCompile(q.Reject).MatchString(answer))
}

// calls yalnızca beklenen aracın, beklenen girdiyle ve başka araç çağrılmadan istendiğine bakar.
func (q Question) calls(got []engine.ToolCall) bool {
	if q.Tool == "" || len(got) != 1 || got[0].Name != q.Tool {
		return q.Tool == "" && len(got) == 0
	}
	var args map[string]any
	if json.Unmarshal(got[0].Arguments, &args) != nil {
		return false
	}
	for name, want := range q.Args {
		if text, _ := args[name].(string); !regexp.MustCompile(want).MatchString(text) {
			return false
		}
	}
	return true
}

func Questions() []Question { return parse(turkish) }

func ToolQuestions() []Question { return parse(toolSet) }

func parse(raw []byte) (out []Question) {
	if err := json.Unmarshal(raw, &out); err != nil {
		panic(err)
	}
	return out
}

// toolSpecs servisin araçlarına, çağrılmaması gereken bir silme aracı ekler.
func toolSpecs() (out []engine.ToolSpec) {
	for _, t := range runs.Builtins(nil, nil, nil) {
		out = append(out, engine.ToolSpec{Name: t.Name, Description: t.Description, Parameters: t.Parameters})
	}
	return append(out, engine.ToolSpec{Name: "delete_file", Description: "Bir dosyayı siler.",
		Parameters: json.RawMessage(`{"type":"object","properties":{"name":{"type":"string"}},"required":["name"]}`)})
}

type Answer struct {
	Model        string `json:"model"`
	QuestionID   string `json:"questionId,omitempty"`
	Topic        string `json:"topic,omitempty"`
	Prompt       string `json:"prompt"`
	Text         string `json:"text"`
	Done         bool   `json:"done"`
	Passed       *bool  `json:"passed,omitempty"` // yalnızca puanlanan sorularda
	ErrorCode    string `json:"errorCode,omitempty"`
	OutputTokens int    `json:"outputTokens"`
	DurationMS   int64  `json:"durationMs"`
}

type Job struct {
	Kind      string   `json:"kind"` // exam, tools ya da compare
	Models    []string `json:"models"`
	Running   bool     `json:"running"`
	Cancelled bool     `json:"cancelled"`
	Answers   []Answer `json:"answers"`
}

type Chatter interface {
	Chat(ctx context.Context, req engine.ChatRequest, onText func(string)) (engine.Result, error)
}

// GPU sohbetlerle ortak ekran kartı sırasıdır.
type GPU interface {
	Exclusive(ctx context.Context, fn func() error) error
	ContextTokens(model string) int
}

type Runner struct {
	engine Chatter
	gpu    GPU
	store  *store.Store

	mu     sync.Mutex
	job    *Job
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

func New(e Chatter, g GPU, s *store.Store) *Runner { return &Runner{engine: e, gpu: g, store: s} }

func (r *Runner) StartExam(models []string) error { return r.start("exam", Questions(), models) }

// StartTools modellerin doğru aracı doğru girdiyle çağırıp çağırmadığını ölçer; araçlar çalıştırılmaz.
func (r *Runner) StartTools(models []string) error {
	return r.start("tools", ToolQuestions(), models)
}

func (r *Runner) StartCompare(prompt string, models []string) error {
	prompt = strings.TrimSpace(prompt)
	if prompt == "" || len(models) != 2 {
		return ErrInput
	}
	return r.start("compare", []Question{{Prompt: prompt}}, models)
}

func (r *Runner) start(kind string, questions []Question, models []string) error {
	if len(models) == 0 {
		return ErrInput
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.job != nil && r.job.Running {
		return ErrBusy
	}
	j := &Job{Kind: kind, Models: models, Running: true}
	for _, m := range models {
		for _, q := range questions {
			j.Answers = append(j.Answers, Answer{Model: m, QuestionID: q.ID, Topic: q.Topic, Prompt: q.Prompt})
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	r.job, r.cancel = j, cancel
	r.wg.Add(1)
	go r.run(ctx, j, questions)
	return nil
}

func (r *Runner) run(ctx context.Context, j *Job, questions []Question) {
	defer r.wg.Done()
	n := len(questions)
	for mi, model := range j.Models {
		for qi, q := range questions {
			r.ask(ctx, j.Kind, &j.Answers[mi*n+qi], q)
		}
		if j.Kind != "compare" && ctx.Err() == nil {
			r.save(j.Kind, model, j.Answers[mi*n:(mi+1)*n])
		}
	}
	r.mu.Lock()
	j.Running, j.Cancelled = false, ctx.Err() != nil
	r.mu.Unlock()
	r.cancel()
}

func (r *Runner) ask(ctx context.Context, kind string, a *Answer, q Question) {
	zero := 0.0
	req := engine.ChatRequest{Model: a.Model, Messages: []engine.Message{{Role: "user", Content: q.Prompt}},
		ContextTokens: r.gpu.ContextTokens(a.Model), MaxTokens: answerTokens, Temperature: &zero}
	if kind == "tools" {
		req.Tools = toolSpecs()
	}
	var res engine.Result
	err := r.gpu.Exclusive(ctx, func() (err error) {
		res, err = r.engine.Chat(ctx, req, func(s string) {
			r.mu.Lock()
			a.Text += s
			r.mu.Unlock()
		})
		return err
	})
	r.mu.Lock()
	defer r.mu.Unlock()
	if ctx.Err() != nil {
		return
	}
	a.Done, a.OutputTokens = true, res.OutputTokens
	a.DurationMS = res.Generation.Milliseconds()
	if err != nil {
		a.ErrorCode = runs.ErrorCode(err)
	}
	switch kind {
	case "exam":
		passed := err == nil && q.passes(a.Text)
		a.Passed = &passed
	case "tools":
		passed := err == nil && q.calls(res.Calls)
		a.Passed = &passed
		for _, c := range res.Calls {
			a.Text += "\n" + c.Name + " " + string(c.Arguments)
		}
		a.Text = strings.TrimSpace(a.Text)
	}
}

// save motor hatası olan sınamayı kaydetmez: o puan modelin değil, bağlantının puanı olurdu.
func (r *Runner) save(kind, model string, answers []Answer) {
	run := store.EvalRun{Kind: kind, Model: model, Total: len(answers)}
	for _, a := range answers {
		if a.ErrorCode != "" {
			return
		}
		if *a.Passed {
			run.Passed++
		}
		run.OutputTokens += a.OutputTokens
		run.DurationMS += a.DurationMS
	}
	body, err := json.Marshal(answers)
	if err == nil {
		run.Answers = string(body)
		err = r.store.SaveEvalRun(context.Background(), store.LocalUserID, run)
	}
	if err != nil {
		slog.Error("sınama kaydedilemedi", "model", model, "hata", err)
	}
}

// Current son denemenin kopyasını döner.
func (r *Runner) Current() *Job {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.job == nil {
		return nil
	}
	j := *r.job
	j.Answers = append([]Answer(nil), r.job.Answers...)
	return &j
}

func (r *Runner) Scores(ctx context.Context, kind string) ([]store.EvalRun, error) {
	return r.store.LatestEvalRuns(ctx, store.LocalUserID, kind)
}

func (r *Runner) Cancel() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.cancel != nil {
		r.cancel()
	}
}

func (r *Runner) Shutdown() { r.Cancel(); r.wg.Wait() }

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
}

func (q Question) passes(answer string) bool {
	return regexp.MustCompile(q.Expect).MatchString(answer) &&
		(q.Reject == "" || !regexp.MustCompile(q.Reject).MatchString(answer))
}

func Questions() []Question {
	var out []Question
	if err := json.Unmarshal(turkish, &out); err != nil {
		panic(err)
	}
	return out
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
	Kind      string   `json:"kind"` // exam ya da compare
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
	ContextTokens() int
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
			r.ask(ctx, &j.Answers[mi*n+qi], q)
		}
		if j.Kind == "exam" && ctx.Err() == nil {
			r.save(model, j.Answers[mi*n:(mi+1)*n])
		}
	}
	r.mu.Lock()
	j.Running, j.Cancelled = false, ctx.Err() != nil
	r.mu.Unlock()
	r.cancel()
}

func (r *Runner) ask(ctx context.Context, a *Answer, q Question) {
	zero := 0.0
	var res engine.Result
	err := r.gpu.Exclusive(ctx, func() (err error) {
		res, err = r.engine.Chat(ctx, engine.ChatRequest{
			Model: a.Model, Messages: []engine.Message{{Role: "user", Content: q.Prompt}},
			ContextTokens: r.gpu.ContextTokens(), MaxTokens: answerTokens, Temperature: &zero,
		}, func(s string) {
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
	if q.Expect != "" {
		passed := err == nil && q.passes(a.Text)
		a.Passed = &passed
	}
}

// save motor hatası olan sınamayı kaydetmez: o puan modelin değil, bağlantının puanı olurdu.
func (r *Runner) save(model string, answers []Answer) {
	run := store.EvalRun{Model: model, Total: len(answers)}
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

func (r *Runner) Scores(ctx context.Context) ([]store.EvalRun, error) {
	return r.store.LatestEvalRuns(ctx, store.LocalUserID)
}

func (r *Runner) Cancel() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.cancel != nil {
		r.cancel()
	}
}

func (r *Runner) Shutdown() { r.Cancel(); r.wg.Wait() }

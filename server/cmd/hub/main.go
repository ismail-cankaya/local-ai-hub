package main

import (
	"context"
	"errors"
	"flag"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/access"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/api"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/apps"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/artifacts"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/bridge"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/browser"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/config"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/connections"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/desktop"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/engine"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/engine/ollama"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/evals"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/hardware"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/helpers"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/jobs"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/knowledge"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/library"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/paint"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/runs"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/sandbox"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/schedule"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/speech"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/store"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/study"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/tools"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/update"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/voice"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/websearch"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/webui"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/workspace"
)

// Derlenirken konur; updateKey boşsa program kendini güncellemez.
var version, updateKey = "dev", ""

func main() {
	if err := start(); err != nil && !errors.Is(err, flag.ErrHelp) {
		slog.Error("servis durdu", "hata", err)
		os.Exit(1)
	}
}

func start() error {
	cfg, err := config.Parse(os.Args[1:])
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	dir := update.NewDir(cfg.DataDir)
	if !cfg.Worker {
		asked, _, err := desktop.Listen(ctx, cfg.Addr, desktop.StopService)
		if err != nil {
			slog.Warn("kapatma isteği dinlenemiyor", "hata", err)
		}
		go func() {
			select {
			case <-asked:
				stop()
			case <-ctx.Done():
			}
		}()
		l := &update.Launcher{Dir: dir, Version: version, Addr: cfg.Addr, Args: os.Args[1:], Self: func(ctx context.Context, undoSince int64) (bool, error) {
			return serve(ctx, cfg, dir, undoSince)
		}}
		return l.Run(ctx)
	}
	// Başlatıcı kapanınca ya da ölünce girdi kapanır; alt süreç yalnız kalmaz.
	go func() {
		_, _ = io.Copy(io.Discard, os.Stdin)
		stop()
	}()
	again, err := serve(ctx, cfg, dir, cfg.UndoSince)
	if again && err == nil {
		os.Exit(update.SwitchCode)
	}
	return err
}

// serve servisi çalıştırır; geri yüklemede yeniden açar. again, başka bir sürüme geçileceğini söyler.
func serve(ctx context.Context, cfg config.Config, dir *update.Dir, undoSince int64) (again bool, err error) {
	if undoSince != 0 {
		if err := store.UndoUpgrade(ctx, filepath.Join(cfg.DataDir, "hub.db"), time.UnixMilli(undoSince)); err != nil {
			return false, err
		}
	}
	for {
		end, err := run(ctx, cfg, dir)
		if err != nil || end != endRestart {
			return end == endSwitch, err
		}
		slog.Info("servis yeniden açılıyor")
	}
}

type ending int

const (
	endStop    ending = iota
	endRestart        // geri yükleme gibi bir iş yeniden açılış istedi
	endSwitch         // başka bir sürüm çalışacak
)

// run servisi kapanana kadar çalıştırır.
func run(parent context.Context, cfg config.Config, dir *update.Dir) (end ending, err error) {
	st, err := store.Open(filepath.Join(cfg.DataDir, "hub.db"))
	if err != nil {
		return endStop, err
	}
	defer st.Close()
	_, port, _ := net.SplitHostPort(cfg.Addr) // config denetledi
	eng := ollama.New(cfg.OllamaURL)
	var manager *runs.Manager
	index := knowledge.New(st, eng, func(ctx context.Context, fn func() error) error { return manager.Exclusive(ctx, fn) })
	search := websearch.New(st)
	helperDir := filepath.Join(cfg.DataDir, "helpers")
	installer := helpers.New(helperDir, slices.Concat(speech.Catalog, voice.Catalog, paint.Catalog, sandbox.Catalog, workspace.Catalog))
	python := sandbox.New(st, installer)
	closed := workspace.NewWSL(filepath.Join(cfg.DataDir, "linux"), cfg.OwnData, installer)
	projects := workspace.New(st, filepath.Join(cfg.DataDir, "workspaces"), closed)
	computer := bridge.New(st, version)
	surfer := browser.New(browser.Options{Dir: filepath.Join(cfg.DataDir, "browser"), Dial: websearch.DialPublic, Headless: cfg.Headless})
	defer surfer.Close()
	toolbox := tools.NewBox(st, slices.Concat(runs.Builtins(st, index, search), []tools.Tool{python.Tool()}, projects.Tools(), computer.Tools(), surfer.Tools())...)
	connected := connections.New(st, filepath.Join(cfg.DataDir, "connections"))
	toolbox.Extend(connected.Tools)
	const contextTokens = 8192
	manager = runs.New(st, eng, runs.Options{ContextTokens: contextTokens, FlushEvery: 500 * time.Millisecond, Search: index, Web: search, Tools: toolbox, NotifyAfter: 20 * time.Second, AskAfter: 15 * time.Second})
	background := jobs.NewManager(st, manager, eng, jobs.Options{Tools: toolbox, Web: search, RetryIn: 20 * time.Second})
	timetable := schedule.New(st, background)
	editor := artifacts.New(st, eng, manager.Exclusive, contextTokens)
	lessons := study.New(st, eng, manager.Exclusive, contextTokens)
	exams := evals.New(eng, manager, st)
	downloads := library.New(eng, func() (int64, error) {
		d, err := hardware.ReadDisk(hardware.ModelsDir())
		return d.Free, err
	})

	helperDownloads := library.New(installer, func() (int64, error) {
		d, err := hardware.ReadDisk(helperDir)
		return d.Free, err
	})
	pictures := paint.New(st, installer, manager.Exclusive, func(ctx context.Context) error { return engine.UnloadAll(ctx, eng) })
	dictation := speech.New(st, installer, filepath.Join(cfg.DataDir, "speech"))

	ctx, stop := context.WithCancel(parent)
	defer stop()

	var switching, yielded atomic.Bool
	updater := update.NewUpdater(dir, version, cfg.Updates, updateKey, func() bool { return manager.Active() || background.Active() }, func() { switching.Store(true); stop() })
	defer updater.Shutdown()
	srv := &http.Server{
		Handler: api.New(api.Options{Version: version, Port: port, Web: webui.FS(), Store: st, Engine: eng, Runs: manager,
			ModelStore: eng, Downloads: downloads, Evals: exams, Knowledge: index, Search: search, Artifacts: editor, Studies: lessons, Access: access.New(st),
			Speech: dictation, Voice: voice.New(st, installer), Paint: pictures, Tools: toolbox, Connections: connected, Bridge: computer, Sandbox: python, Jobs: background, Schedules: timetable, Workspaces: projects, WorkspaceEnv: closed, Apps: apps.New(st, eng, manager, index), Helpers: installer, HelperDownloads: helperDownloads, Updates: updater, Print: surfer.Print, Restart: stop}),
		// Kapanışta açık akışlar bu bağlamla biter; yoksa kapanış onları beklerdi.
		BaseContext:       func(net.Listener) context.Context { return ctx },
		ReadHeaderTimeout: 10 * time.Second,
	}
	// Kapı önce alınır: ikinci kopya, çalışan servisin üretimlerini "yarıda kaldı" yapamaz.
	ln, err := net.Listen("tcp", cfg.Addr)
	if err != nil {
		return endStop, err
	}
	if err := st.InterruptRunning(ctx); err != nil {
		return endStop, err
	}
	if err := st.PruneUploads(ctx, time.Now().Add(-24*time.Hour)); err != nil {
		return endStop, err
	}
	if err := projects.Prune(ctx); err != nil {
		slog.Error("eski proje kopyaları silinemedi", "hata", err)
	}
	if err := background.Resume(ctx); err != nil {
		return endStop, err
	}
	if cfg.Yield {
		asked, _, err := desktop.Listen(ctx, cfg.Addr, desktop.YieldPort)
		if err != nil {
			slog.Warn("yer bırakma isteği dinlenemiyor", "hata", err)
		}
		go func() {
			select {
			case <-asked:
			case <-ctx.Done():
				return
			}
			for manager.Active() || background.Active() { // süren cevap yarım kalmasın
				select {
				case <-time.After(time.Second):
				case <-ctx.Done():
					return
				}
			}
			yielded.Store(true)
			stop()
		}()
	}
	go dailyBackups(ctx, st)
	indexing := make(chan struct{})
	go func() { defer close(indexing); index.Run(ctx) }()
	timing := make(chan struct{})
	go func() { defer close(timing); timetable.Run(ctx) }()
	failed := make(chan error, 1)
	go func() { failed <- srv.Serve(ln) }()
	slog.Info("servis açıldı", "adres", "http://"+cfg.Addr, "sürüm", version, "veri", cfg.DataDir)

	select {
	case err := <-failed:
		return endStop, err
	case <-ctx.Done():
	}
	<-indexing
	<-timing
	downloads.Shutdown()
	helperDownloads.Shutdown()
	dictation.Shutdown()
	pictures.Shutdown()
	exams.Shutdown()
	editor.Shutdown()
	lessons.Shutdown()
	background.Shutdown() // cevaplardan önce: yarım adım yarım kalsın, açılışta sürsün
	connected.Shutdown()
	projects.Shutdown()
	closed.Shutdown()
	manager.Shutdown() // akışlar da böylece kapanır
	shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdown); err != nil {
		slog.Warn("bağlantılar beklenmeden kapatıldı", "hata", err)
		srv.Close()
	}
	switch {
	case parent.Err() != nil || yielded.Load():
		return endStop, nil
	case switching.Load():
		return endSwitch, nil
	}
	return endRestart, nil
}

// dailyBackups saat başı bakar; bilgisayar uykudan kalkınca da o günün yedeği alınır.
func dailyBackups(ctx context.Context, st *store.Store) {
	tick := time.NewTicker(time.Hour)
	defer tick.Stop()
	for {
		if err := st.DailyBackup(ctx, time.Now()); err != nil && ctx.Err() == nil {
			slog.Error("günlük yedek alınamadı", "hata", err)
		}
		select {
		case <-tick.C:
		case <-ctx.Done():
			return
		}
	}
}

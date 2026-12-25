package main

import (
	"context"
	"errors"
	"flag"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/access"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/api"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/config"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/engine/ollama"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/evals"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/hardware"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/library"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/runs"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/store"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/webui"
)

var version = "dev"

func main() {
	if err := run(); err != nil && !errors.Is(err, flag.ErrHelp) {
		slog.Error("servis durdu", "hata", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Parse(os.Args[1:])
	if err != nil {
		return err
	}
	st, err := store.Open(filepath.Join(cfg.DataDir, "hub.db"))
	if err != nil {
		return err
	}
	defer st.Close()
	_, port, _ := net.SplitHostPort(cfg.Addr) // config denetledi
	eng := ollama.New(cfg.OllamaURL)
	manager := runs.New(st, eng, runs.Options{ContextTokens: 8192, FlushEvery: 500 * time.Millisecond})
	exams := evals.New(eng, manager, st)
	downloads := library.New(eng, func() (int64, error) {
		d, err := hardware.ReadDisk(hardware.ModelsDir())
		return d.Free, err
	})

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	srv := &http.Server{
		Handler: api.New(api.Options{Version: version, Port: port, Web: webui.FS(), Store: st, Engine: eng, Runs: manager,
			ModelStore: eng, Downloads: downloads, Evals: exams, Access: access.New(st)}),
		// Kapanışta açık akışlar bu bağlamla biter; yoksa kapanış onları beklerdi.
		BaseContext:       func(net.Listener) context.Context { return ctx },
		ReadHeaderTimeout: 10 * time.Second,
	}
	// Kapı önce alınır: ikinci kopya, çalışan servisin üretimlerini "yarıda kaldı" yapamaz.
	ln, err := net.Listen("tcp", cfg.Addr)
	if err != nil {
		return err
	}
	if err := st.InterruptRunning(ctx); err != nil {
		return err
	}
	failed := make(chan error, 1)
	go func() { failed <- srv.Serve(ln) }()
	slog.Info("servis açıldı", "adres", "http://"+cfg.Addr, "sürüm", version, "veri", cfg.DataDir)

	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}
	downloads.Shutdown()
	exams.Shutdown()
	manager.Shutdown() // akışlar da böylece kapanır
	shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return srv.Shutdown(shutdown)
}

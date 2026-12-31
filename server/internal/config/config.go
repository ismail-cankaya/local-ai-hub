// Package config komut satırı ayarlarını okur ve yerel olmayan adresleri reddeder.
package config

import (
	"errors"
	"flag"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
)

type Config struct {
	Addr      string
	DataDir   string
	OwnData   bool // varsayılan veri klasörü
	OllamaURL string
	Updates   string // yeni sürümlerin yayımlandığı sayfa
	Headless  bool   // tarayıcı penceresiz açılır; yalnızca deneme için
	Worker    bool   // başlatıcının açtığı alt süreç
	Yield     bool   // istenince yerini kullanıcının oturumundaki servise bırakır
	UndoSince int64  // geri alınan denemenin başladığı an, ms
}

func Parse(args []string) (Config, error) {
	var c Config
	fs := flag.NewFlagSet("local-ai-hub", flag.ContinueOnError)
	fs.StringVar(&c.Addr, "addr", "127.0.0.1:7410", "dinlenecek yerel adres")
	fs.StringVar(&c.DataDir, "data", "", "veri klasörü (varsayılan: %LOCALAPPDATA%\\local-ai-hub)")
	fs.StringVar(&c.OllamaURL, "ollama", "http://127.0.0.1:11434", "Ollama adresi")
	fs.StringVar(&c.Updates, "updates", "https://github.com/ismail-cankaya/local-ai-hub/releases", "yeni sürümlerin sayfası")
	fs.BoolVar(&c.Headless, "headless-browser", false, "modelin tarayıcısı penceresiz açılır (deneme)")
	fs.BoolVar(&c.Worker, "worker", false, "başlatıcı kullanır")
	fs.BoolVar(&c.Yield, "yield", false, "tepsi programı kullanır")
	fs.Int64Var(&c.UndoSince, "undo-since", 0, "başlatıcı kullanır")
	if err := fs.Parse(args); err != nil {
		return c, err
	}
	host, _, err := net.SplitHostPort(c.Addr)
	if err != nil {
		return c, fmt.Errorf("adres okunamadı: %w", err)
	}
	if !isLoopback(host) {
		return c, fmt.Errorf("servis yalnızca yerel adreste açılır, verilen: %s", c.Addr)
	}
	u, err := url.Parse(c.OllamaURL)
	if err != nil || u.Scheme != "http" || !isLoopback(u.Hostname()) {
		return c, errors.New("Ollama adresi http://127.0.0.1:<port> biçiminde olmalı")
	}
	if u, err := url.Parse(c.Updates); err != nil || u.Scheme != "https" && !(u.Scheme == "http" && isLoopback(u.Hostname())) {
		return c, errors.New("güncelleme sayfası https olmalı")
	}
	if c.DataDir == "" {
		base, err := os.UserCacheDir() // Windows'ta %LOCALAPPDATA%
		if err != nil {
			return c, err
		}
		c.DataDir, c.OwnData = filepath.Join(base, "local-ai-hub"), true
	}
	return c, nil
}

func isLoopback(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

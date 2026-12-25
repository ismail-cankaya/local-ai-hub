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
}

func Parse(args []string) (Config, error) {
	var c Config
	fs := flag.NewFlagSet("local-ai-hub", flag.ContinueOnError)
	fs.StringVar(&c.Addr, "addr", "127.0.0.1:7410", "dinlenecek yerel adres")
	fs.StringVar(&c.DataDir, "data", "", "veri klasörü (varsayılan: %LOCALAPPDATA%\\local-ai-hub)")
	fs.StringVar(&c.OllamaURL, "ollama", "http://127.0.0.1:11434", "Ollama adresi")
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

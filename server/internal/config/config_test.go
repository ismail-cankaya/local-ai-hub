package config

import "testing"

func TestParseAcceptsLoopbackAddresses(t *testing.T) {
	for _, addr := range []string{"127.0.0.1:7410", "localhost:7410"} {
		c, err := Parse([]string{"-addr", addr, "-data", "x"})
		if err != nil {
			t.Fatalf("%s: %v", addr, err)
		}
		if c.Addr != addr || c.DataDir != "x" {
			t.Fatalf("beklenmeyen ayar: %+v", c)
		}
	}
}

func TestParseRejectsNetworkAddresses(t *testing.T) {
	for _, addr := range []string{"0.0.0.0:7410", ":7410", "192.168.1.5:7410", "[::]:7410", "example.com:80", "127.0.0.1"} {
		if _, err := Parse([]string{"-addr", addr, "-data", "x"}); err == nil {
			t.Errorf("%s kabul edildi", addr)
		}
	}
}

func TestParseRejectsRemoteOllama(t *testing.T) {
	if _, err := Parse([]string{"-data", "x", "-ollama", "http://192.168.1.5:11434"}); err == nil {
		t.Fatal("uzaktaki Ollama adresi kabul edildi")
	}
}

func TestParseDefaults(t *testing.T) {
	c, err := Parse(nil)
	if err != nil {
		t.Fatal(err)
	}
	if c.Addr != "127.0.0.1:7410" || c.OllamaURL != "http://127.0.0.1:11434" || c.DataDir == "" {
		t.Fatalf("beklenmeyen varsayılan: %+v", c)
	}
}

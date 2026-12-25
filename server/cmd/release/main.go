// release yayımlanacak dosyaların imzalı bildirimini yazar (ADR-0039). Servisin parçası değildir.
package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/update"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	keyFile := flag.String("key", "", "gizli anahtar dosyası")
	create := flag.Bool("create", false, "anahtar yoksa üretir")
	version := flag.String("version", "", "yayımlanan sürüm; boşsa yalnızca açık anahtar yazılır")
	dir := flag.String("dir", "", "yayımlanacak dosyaların klasörü")
	flag.Parse()
	raw, err := os.ReadFile(*keyFile)
	if errors.Is(err, os.ErrNotExist) && *create {
		_, key, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			return err
		}
		raw = []byte(base64.StdEncoding.EncodeToString(key.Seed()))
		if err := os.MkdirAll(filepath.Dir(*keyFile), 0o700); err != nil {
			return err
		}
		if err := os.WriteFile(*keyFile, raw, 0o600); err != nil {
			return err
		}
	} else if err != nil {
		return err
	}
	seed, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(raw)))
	if err != nil || len(seed) != ed25519.SeedSize {
		return errors.New("anahtar dosyası bozuk")
	}
	key := ed25519.NewKeyFromSeed(seed)
	if *version == "" {
		fmt.Println(base64.StdEncoding.EncodeToString(key.Public().(ed25519.PublicKey)))
		return nil
	}
	r := update.Release{Version: *version, Files: map[string]update.File{}}
	for _, name := range []string{update.ServiceFile, update.AppFile} {
		body, err := os.ReadFile(filepath.Join(*dir, name))
		if errors.Is(err, os.ErrNotExist) && name == update.AppFile {
			continue
		}
		if err != nil {
			return err
		}
		sum := sha256.Sum256(body)
		r.Files[name] = update.File{Size: int64(len(body)), SHA256: hex.EncodeToString(sum[:])}
	}
	signed, err := update.Sign(r, key)
	if err != nil {
		return err
	}
	if _, err := update.Open(signed, key.Public().(ed25519.PublicKey)); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(*dir, update.Manifest), signed, 0o644)
}

// Package update imzalı yeni sürümü indirir, dener ve bozuksa eskisine döner (ADR-0039).
package update

import (
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
)

const (
	ServiceFile = "local-ai-hub.exe"
	AppFile     = "local-ai-hub.apk"
	Manifest    = "update.json"
	signContext = "local-ai-hub-update-v1\n" // imza başka bir amaçla kullanılamasın
)

var ErrSignature = errors.New("güncelleme bildiriminin imzası geçersiz")

type File struct {
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

// Release yayımlanan sürümdür; Files dosya adına göredir.
type Release struct {
	Version string          `json:"version"`
	Files   map[string]File `json:"files"`
}

type envelope struct {
	Payload   []byte `json:"payload"`
	Signature []byte `json:"signature"`
}

func Sign(r Release, key ed25519.PrivateKey) ([]byte, error) {
	payload, err := json.Marshal(r)
	if err != nil {
		return nil, err
	}
	return json.Marshal(envelope{payload, ed25519.Sign(key, append([]byte(signContext), payload...))})
}

// Open imzası doğru bildirimi okur; imza denetlenmeden içerik ayrıştırılmaz.
func Open(raw []byte, key ed25519.PublicKey) (r Release, err error) {
	var e envelope
	if json.Unmarshal(raw, &e) != nil || len(key) != ed25519.PublicKeySize || !ed25519.Verify(key, append([]byte(signContext), e.Payload...), e.Signature) {
		return r, ErrSignature
	}
	if err := json.Unmarshal(e.Payload, &r); err != nil {
		return r, err
	}
	if _, ok := parse(r.Version); !ok || r.Files[ServiceFile].Size <= 0 {
		return r, errors.New("güncelleme bildirimi eksik")
	}
	return r, nil
}

// parse yalnızca üç sayılı sürümü kabul eder; sürüm klasör adı olarak da kullanılır.
func parse(v string) (out [3]int, ok bool) {
	parts := strings.Split(v, ".")
	if len(parts) != 3 {
		return out, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || strconv.Itoa(n) != p || n < 0 {
			return out, false
		}
		out[i] = n
	}
	return out, true
}

// Newer a'nın b'den yeni olduğunu söyler; okunamayan sürüm hiçbir şeyden yeni ya da eski değildir.
func Newer(a, b string) bool {
	x, ok1 := parse(a)
	y, ok2 := parse(b)
	if !ok1 || !ok2 {
		return false
	}
	for i := range x {
		if x[i] != y[i] {
			return x[i] > y[i]
		}
	}
	return false
}

// Package documents dosyalardan, yer adlarıyla birlikte metin çıkarır (ADR-0015).
package documents

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/encoding/unicode"
)

var (
	ErrUnsupported = errors.New("bu dosya türü okunamıyor")
	ErrBroken      = errors.New("dosya bozuk")
	ErrLocked      = errors.New("dosya parolalı")
	ErrNoText      = errors.New("dosyada metin yok")
	ErrTooBig      = errors.New("dosya çok büyük")
)

const (
	MaxBytes = 25 << 20
	MaxPart  = 4000 // bir bölümün en çok karakteri

	maxUnzipped = 100 << 20
	maxText     = 2_000_000 // karakter
	linesPer    = 20
	rowsPer     = 40
)

// Part dosyanın adı konmuş bir bölümüdür: "sayfa 3", "satır 1-60".
type Part struct{ Label, Text string }

func Extract(ctx context.Context, name string, data []byte) ([]Part, error) {
	if len(data) > MaxBytes {
		return nil, ErrTooBig
	}
	var parts []Part
	var err error
	switch strings.ToLower(filepath.Ext(name)) {
	case ".pdf":
		parts, err = readPDF(ctx, data)
	case ".docx":
		parts, err = readWord(data)
	case ".xlsx", ".xlsm":
		parts, err = readExcel(data)
	default:
		parts, err = readText(data)
	}
	if err != nil {
		return nil, err
	}
	return tidy(parts)
}

// tidy boş bölümleri atar, uzunları aynı adla böler.
func tidy(parts []Part) ([]Part, error) {
	var out []Part
	total := 0
	for _, p := range parts {
		p.Text = strings.TrimSpace(strings.ToValidUTF8(strings.ReplaceAll(p.Text, "\x00", ""), ""))
		if p.Text == "" {
			continue
		}
		if total += utf8.RuneCountInString(p.Text); total > maxText {
			return nil, ErrTooBig
		}
		out = append(out, p)
	}
	if len(out) == 0 {
		return nil, ErrNoText
	}
	return Split(out, MaxPart), nil
}

// Split uzun bölümleri aynı adla, en çok limit karaktere böler.
func Split(parts []Part, limit int) (out []Part) {
	for _, p := range parts {
		for _, text := range split(p.Text, limit) {
			out = append(out, Part{p.Label, text})
		}
	}
	return out
}

// Code hatanın arayüzdeki kodudur; bilinmeyen hatada boştur.
func Code(err error) string {
	for code, want := range map[string]error{
		"file_unsupported": ErrUnsupported, "file_broken": ErrBroken, "file_locked": ErrLocked, "file_no_text": ErrNoText, "file_too_big": ErrTooBig,
	} {
		if errors.Is(err, want) {
			return code
		}
	}
	return ""
}

// split metni en çok limit karakterlik parçalara, olabildiğince satır ya da boşlukta böler.
func split(text string, limit int) (out []string) {
	r := []rune(text)
	for len(r) > limit {
		cut := limit
		for _, sep := range []rune{'\n', ' '} {
			i := limit
			for i > limit/2 && r[i-1] != sep {
				i--
			}
			if i > limit/2 {
				cut = i
				break
			}
		}
		out = append(out, strings.TrimSpace(string(r[:cut])))
		r = r[cut:]
	}
	return append(out, strings.TrimSpace(string(r)))
}

func readText(data []byte) ([]Part, error) {
	text, err := decode(data)
	if err != nil {
		return nil, err
	}
	lines := strings.Split(strings.TrimRight(strings.ReplaceAll(text, "\r\n", "\n"), "\n"), "\n")
	var parts []Part
	for from := 0; from < len(lines); from += linesPer {
		to := min(len(lines), from+linesPer)
		parts = append(parts, Part{fmt.Sprintf("satır %d-%d", from+1, to), strings.Join(lines[from:to], "\n")})
	}
	return parts, nil
}

func decode(data []byte) (string, error) {
	switch {
	case bytes.HasPrefix(data, []byte{0xff, 0xfe}), bytes.HasPrefix(data, []byte{0xfe, 0xff}):
		out, err := unicode.UTF16(unicode.LittleEndian, unicode.UseBOM).NewDecoder().Bytes(data)
		return string(out), err
	case bytes.IndexByte(data, 0) >= 0:
		return "", ErrUnsupported
	case utf8.Valid(data):
		return strings.TrimPrefix(string(data), "\ufeff"), nil
	default: // eski Windows dosyaları
		out, err := charmap.Windows1254.NewDecoder().Bytes(data)
		return string(out), err
	}
}

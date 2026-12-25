package documents

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/xuri/excelize/v2"
)

// ole parolalı ya da eski biçimli Office dosyasının başlangıcıdır.
var ole = []byte{0xd0, 0xcf, 0x11, 0xe0}

func openZip(data []byte) (*zip.Reader, error) {
	if bytes.HasPrefix(data, ole) {
		return nil, ErrLocked
	}
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, ErrBroken
	}
	var total uint64
	for _, f := range z.File {
		if total += f.UncompressedSize64; total > maxUnzipped {
			return nil, ErrTooBig
		}
	}
	return z, nil
}

func readWord(data []byte) ([]Part, error) {
	z, err := openZip(data)
	if err != nil {
		return nil, err
	}
	f, err := z.Open("word/document.xml")
	if err != nil {
		return nil, ErrBroken
	}
	defer f.Close()
	text, err := wordText(io.LimitReader(f, maxUnzipped))
	if err != nil {
		return nil, ErrBroken
	}
	var parts []Part
	for i, s := range split(text, MaxPart*2/3) {
		parts = append(parts, Part{fmt.Sprintf("bölüm %d", i+1), s})
	}
	return parts, nil
}

func wordText(r io.Reader) (string, error) {
	var out, line strings.Builder
	cells := 0 // içinde bulunulan tablo hücresi derinliği
	inText := false
	d := xml.NewDecoder(r)
	for {
		tok, err := d.Token()
		if errors.Is(err, io.EOF) {
			return out.String(), nil
		}
		if err != nil {
			return "", err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "t":
				inText = true
			case "tab":
				line.WriteByte('\t')
			case "br", "cr":
				line.WriteByte('\n')
			case "tc":
				cells++
			}
		case xml.CharData:
			if inText {
				line.Write(t)
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "t":
				inText = false
			case "tc":
				cells--
				line.WriteString(" | ")
			case "p":
				if cells > 0 {
					line.WriteByte(' ')
					continue
				}
				fallthrough
			case "tr":
				if text := strings.Trim(line.String(), " |\n"); text != "" {
					out.WriteString(strings.Join(strings.FieldsFunc(text, func(r rune) bool { return r == ' ' }), " ") + "\n")
				}
				line.Reset()
			}
		}
	}
}

func readExcel(data []byte) ([]Part, error) {
	if _, err := openZip(data); err != nil {
		return nil, err
	}
	f, err := excelize.OpenReader(bytes.NewReader(data), excelize.Options{UnzipSizeLimit: maxUnzipped, UnzipXMLSizeLimit: maxUnzipped})
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrBroken, err)
	}
	defer f.Close()
	var parts []Part
	for _, sheet := range f.GetSheetList() {
		rows, err := f.GetRows(sheet)
		if err != nil {
			continue // grafik sayfası gibi satırı olmayanlar
		}
		header := ""
		for from := 0; from < len(rows); from += rowsPer {
			to := min(len(rows), from+rowsPer)
			var b strings.Builder
			for _, row := range rows[from:to] {
				if text := strings.TrimRight(strings.Join(row, " | "), " |"); text != "" {
					b.WriteString(text + "\n")
				}
			}
			if b.Len() == 0 {
				continue
			}
			text := b.String()
			if header == "" {
				header, _, _ = strings.Cut(text, "\n")
			} else { // başlık satırı her bölümde yinelenir ki sütunlar anlaşılsın
				text = header + "\n" + text
			}
			parts = append(parts, Part{fmt.Sprintf("%s, satır %d-%d", sheet, from+1, to), text})
		}
	}
	return parts, nil
}

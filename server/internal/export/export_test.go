package export

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"path"
	"strings"
	"testing"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/documents"
)

const report = `# Çay raporu

Kısa bir **giriş**, *eğik* ve ` + "`kod`" + ` ile [bağlantı](https://ornek.test/a?b=1&c=2).

## Bulgular

1. İlk ölçüm
   - alt madde
   - ikinci alt madde

   Maddenin devamı
2. İkinci ölçüm <b>ham</b> & işaret

Araya giren paragraf.

3. Üçten başlayan

- [x] biten iş
- [ ] kalan iş

> Alıntı ğüşıöç İ

| Ülke | Üretim |
|:-----|-------:|
| Türkiye | **1.300** |
| Çin \| Tayvan | 3.000 |

` + "```go\nfunc a() {\n\treturn\n}\n```" + `

---

### Alt başlık

Son söz.
`

// open paketi açar, her XML parçasının geçerli ve her ilişkinin karşılıklı olduğunu denetler.
func open(t *testing.T, data []byte) map[string]string {
	t.Helper()
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	parts := map[string]string{}
	for _, f := range z.File {
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := io.ReadAll(r)
		parts[f.Name] = string(raw)
		for d := xml.NewDecoder(bytes.NewReader(raw)); ; {
			if _, err := d.Token(); err == io.EOF {
				break
			} else if err != nil {
				t.Fatalf("%s: %v", f.Name, err)
			}
		}
	}
	for name, text := range parts {
		if !strings.HasSuffix(name, ".rels") {
			if !strings.Contains(parts["[Content_Types].xml"], `PartName="/`+name+`"`) && name != "[Content_Types].xml" {
				t.Errorf("%s türü bildirilmemiş", name)
			}
			continue
		}
		var rels struct {
			Relationship []struct {
				ID         string `xml:"Id,attr"`
				Target     string `xml:"Target,attr"`
				TargetMode string `xml:"TargetMode,attr"`
			}
		}
		if err := xml.Unmarshal([]byte(text), &rels); err != nil {
			t.Fatal(err)
		}
		for _, r := range rels.Relationship {
			if target := path.Join(path.Dir(path.Dir(name)), r.Target); r.TargetMode == "" && parts[target] == "" {
				t.Errorf("%s içindeki %s yok", name, target)
			}
		}
	}
	return parts
}

func TestWordKeepsStructureAndText(t *testing.T) {
	data, err := Word("Çay raporu", report)
	if err != nil {
		t.Fatal(err)
	}
	doc := open(t, data)["word/document.xml"]
	for _, want := range []string{
		`<w:pStyle w:val="Heading1"/>`, `<w:pStyle w:val="Heading2"/>`, `<w:pStyle w:val="Heading3"/>`, "<w:b/>", "<w:i/>", "<w:tblHeader/>", `<w:jc w:val="right"/>`,
		`<w:ilvl w:val="1"/>`, "&lt;b&gt;ham&lt;/b&gt; &amp; işaret", "Çin | Tayvan", "Alıntı ğüşıöç İ", "☑ ", "☐ ", "<w:br/>",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("%q yok", want)
		}
	}
	// Servisin kendi okuyucusu da aynı metni bulur.
	read, err := documents.Extract(t.Context(), "a.docx", data)
	if err != nil {
		t.Fatal(err)
	}
	text := fmt.Sprint(read)
	for _, want := range []string{"Çay raporu", "Maddenin devamı", "Üçten başlayan", "1.300", "return", "Son söz."} {
		if !strings.Contains(text, want) {
			t.Errorf("okunan metinde %q yok", want)
		}
	}
}

func TestSlidesStartAtHeadingsAndNeverOverflow(t *testing.T) {
	long := report + "\n## Uzun bölüm\n\n" + strings.Repeat("- Uzunca bir madde, satırı dolduracak kadar söz içeriyor ve ikinci satıra taşıyor, sonra biraz daha sürüyor.\n", 30) +
		"\n## Büyük tablo\n\n| a | b |\n|---|---|\n" + strings.Repeat("| x | y |\n", 40) + "\n## Tek paragraf\n\n" + strings.Repeat("Bu cümle uzar gider. ", 200)
	data, err := Slides("başlık", long)
	if err != nil {
		t.Fatal(err)
	}
	parts := open(t, data)
	all, n := "", 0
	for name, text := range parts {
		if strings.HasPrefix(name, "ppt/slides/slide") {
			n++
			all += text
			if rows := strings.Count(text, "<a:tr "); rows > 12 {
				t.Errorf("%s: %d satır", name, rows)
			}
			if items := strings.Count(text, "Uzunca bir madde"); items > 6 {
				t.Errorf("%s: %d madde", name, items)
			}
		}
	}
	if n < 12 || strings.Count(all, "Uzunca bir madde") != 30 || strings.Count(all, "<a:t>x</a:t>") != 40 || strings.Count(all, "Bu cümle uzar gider.") < 190 {
		t.Fatal(n, "slayt; bir şey kayboldu")
	}
	first := parts["ppt/slides/slide1.xml"]
	if !strings.Contains(first, "Çay raporu") || !strings.Contains(first, "ctrTitle") || !strings.Contains(first, "Kısa bir ") {
		t.Fatal(first)
	}
	if !strings.Contains(parts["ppt/slides/slide2.xml"], "Bulgular") {
		t.Fatal(parts["ppt/slides/slide2.xml"])
	}
}

func TestPageRunsNothingAndLoadsNothing(t *testing.T) {
	page := string(Page("A <b>", "# Ş\n\n<script>alert(1)</script>\n\na <i>b</i><br>c\n\n[x](javascript:alert(1)) ![resim](http://disari.test/a.png)\n\n|a|\n|-|\n|b|"))
	if strings.Contains(page, "<script") || strings.Contains(page, "javascript:") || !strings.Contains(page, "default-src 'none'") || !strings.Contains(page, "A &lt;b&gt;") || !strings.Contains(page, "<td>b</td>") || !strings.Contains(page, "a &lt;i&gt;b&lt;/i&gt;<br>c") || !strings.Contains(page, "resim") || strings.Contains(page, "disari") {
		t.Fatal(page)
	}
}

func TestEmptyAndOddInputStillOpens(t *testing.T) {
	for _, text := range []string{"", "düz", "\x00\x01 bozuk \ufffe", "#", "||\n|-|", "- - - a", strings.Repeat("> ", 30) + "derin", strings.Repeat("a", 5000), strings.Repeat("- ", 20) + "x"} {
		for _, write := range []func(string, string) ([]byte, error){Word, Slides} {
			data, err := write("t", text)
			if err != nil {
				t.Fatal(err)
			}
			open(t, data)
		}
	}
}

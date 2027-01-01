package export

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"image"
	"image/png"
	"io"
	"maps"
	"path"
	"slices"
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
		if strings.Contains(f.Name, "/media/") {
			continue
		}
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
			if strings.Contains(name, "/media/") {
				continue
			}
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
	data, err := Word("Çay raporu", report, nil)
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
	data, err := Slides("başlık", long, nil)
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
	page := string(Page("A <b>", "# Ş\n\n<script>alert(1)</script>\n\na <i>b</i><br>c\n\n[x](javascript:alert(1)) ![resim](http://disari.test/a.png)\n\n|a|\n|-|\n|b|", nil))
	if strings.Contains(page, "<script") || strings.Contains(page, "javascript:") || !strings.Contains(page, "default-src 'none'") || !strings.Contains(page, "A &lt;b&gt;") || !strings.Contains(page, "<td>b</td>") || !strings.Contains(page, "a &lt;i&gt;b&lt;/i&gt;<br>c") || !strings.Contains(page, "resim") || strings.Contains(page, "disari") {
		t.Fatal(page)
	}
}

func TestEmptyAndOddInputStillOpens(t *testing.T) {
	for _, text := range []string{"", "düz", "\x00\x01 bozuk \ufffe", "#", "||\n|-|", "- - - a", strings.Repeat("> ", 30) + "derin", strings.Repeat("a", 5000), strings.Repeat("- ", 20) + "x"} {
		for _, write := range []func(string, string, Pictures) ([]byte, error){Word, Slides} {
			data, err := write("t", text, nil)
			if err != nil {
				t.Fatal(err)
			}
			open(t, data)
		}
	}
}

// pixel 2x1 piksellik gerçek bir PNG'dir.
func pixel(t *testing.T) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewGray(image.Rect(0, 0, 2, 1))); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestOwnPicturesAreEmbeddedOthersAreNot(t *testing.T) {
	pic := &Picture{Kind: "png", Data: pixel(t), Width: 1600, Height: 800}
	find := func(address string) *Picture {
		if address == "/api/v1/images/A1" {
			return pic
		}
		return nil
	}
	text := "## Bir\n\nÖnce ![Grafik <1>](/api/v1/images/A1) sonra\n\n- madde\n\n![yabancı](https://ornek.test/a.png)\n\n## İki\n\n![Grafik](/api/v1/images/A1)\n\n| a |\n|---|\n| ![h](/api/v1/images/A1) |\n"
	data, err := Word("t", text, find)
	if err != nil {
		t.Fatal(err)
	}
	parts := open(t, data)
	doc := parts["word/document.xml"]
	if strings.Count(doc, "<w:drawing>") != 2 || !strings.Contains(doc, `descr="Grafik &lt;1&gt;"`) || !strings.Contains(doc, `cx="5943600" cy="2971800"`) || !strings.Contains(doc, "yabancı") || strings.Contains(strings.Join(slices.Collect(maps.Values(parts)), ""), "ornek.test") {
		t.Fatal(doc)
	}
	if parts["word/media/image1.png"] != string(pic.Data) || parts["word/media/image2.png"] != "" {
		t.Fatal("görsel bir kez ve olduğu gibi konmalı")
	}
	data, err = Slides("t", text, find)
	if err != nil {
		t.Fatal(err)
	}
	parts = open(t, data)
	second, third, fourth := parts["ppt/slides/slide2.xml"], parts["ppt/slides/slide3.xml"], parts["ppt/slides/slide4.xml"]
	if !strings.Contains(second, "<p:pic>") || !strings.Contains(second, "madde") || !strings.Contains(second, "sonra") || !strings.Contains(third, "<p:pic>") || !strings.Contains(third, "İki") || !strings.Contains(fourth, "<a:tbl>") || strings.Contains(fourth, "<p:pic>") {
		t.Fatal(second, third, fourth)
	}
	page := string(Page("t", text, find))
	if strings.Count(page, `src="data:image/png;base64,`) != 3 || strings.Contains(page, "ornek.test") || !strings.Contains(page, "yabancı") {
		t.Fatal(page)
	}
}

func TestLongTextDoesNotStayBesidePicture(t *testing.T) {
	pic := &Picture{Kind: "png", Data: pixel(t), Width: 10, Height: 10}
	data, err := Slides("t", "## Bir\n\n![g](x)\n\n"+strings.Repeat("- Dar alana sığmayacak kadar çok madde olduğunda yazı sonraki slayda geçer.\n", 12), func(string) *Picture { return pic })
	if err != nil {
		t.Fatal(err)
	}
	parts := open(t, data)
	total := 0
	for name, text := range parts {
		if n := strings.Count(text, "Dar alana"); strings.HasPrefix(name, "ppt/slides/slide") {
			total += n
			if strings.Contains(text, "<p:pic>") && n > 4 || n > 11 {
				t.Errorf("%s: %d madde", name, n)
			}
		}
	}
	if total != 12 || parts["ppt/slides/slide5.xml"] != "" {
		t.Fatal(total)
	}
}

func TestSpeakerNotesLeaveTheSlide(t *testing.T) {
	data, err := Slides("t", "# Ders\n\nAlt başlık\n\n> Konuşmacı notu: selam ver\n\n## Bir\n\nGörünen\n\n> **Konuşmacı notu:** burada & dur\n>\n> 1. soru sor\n\n> Sıradan alıntı", nil)
	if err != nil {
		t.Fatal(err)
	}
	parts := open(t, data)
	first, second := parts["ppt/notesSlides/notesSlide1.xml"], parts["ppt/notesSlides/notesSlide2.xml"]
	if !strings.Contains(first, ">selam ver<") || !strings.Contains(second, ">burada &amp; dur<") || !strings.Contains(second, ">1. soru sor<") || !strings.Contains(parts["ppt/presentation.xml"], "notesMasterId ") {
		t.Fatal(first, second)
	}
	slides := parts["ppt/slides/slide1.xml"] + parts["ppt/slides/slide2.xml"]
	if strings.Contains(slides, "selam") || strings.Contains(slides, "soru sor") || !strings.Contains(slides, "Sıradan alıntı") || !strings.Contains(slides, "Alt başlık") || parts["ppt/slides/slide3.xml"] != "" {
		t.Fatal(slides)
	}
	if data, _ = Slides("t", "düz", nil); open(t, data)["ppt/notesMasters/notesMaster1.xml"] != "" {
		t.Fatal("not yokken not sayfası konmamalı")
	}
}

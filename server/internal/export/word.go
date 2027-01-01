package export

import (
	"fmt"
	"strings"
)

const (
	wordNS   = `xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main" xmlns:r="` + office + `"`
	pageWide = 9360 // yazı alanı, 1/20 punto
)

type word struct {
	b     strings.Builder
	links [][2]string // ilk dördü stil, numara, alt bilgi ve ayar
	nums  strings.Builder
	seen  map[int]bool
	media media
	drawn int
}

// Word metni .docx yapar.
func Word(title, source string, find Pictures) ([]byte, error) {
	w := &word{media: media{dir: "word/"}, seen: map[int]bool{}, links: [][2]string{{"styles", "styles.xml"}, {"numbering", "numbering.xml"}, {"footer", "footer1.xml"}, {"settings", "settings.xml"}}}
	for _, b := range parse(source, find) {
		w.block(b)
	}
	const word = "officedocument.wordprocessingml."
	return pack(append([]part{
		{"_rels/.rels", "", rels([2]string{"officeDocument", "word/document.xml"}, [2]string{"core", "docProps/core.xml"})},
		core(title),
		{"word/document.xml", word + "document.main", `<w:document ` + wordNS + `><w:body>` + w.b.String() +
			`<w:sectPr><w:footerReference w:type="default" r:id="rId3"/><w:pgSz w:w="11906" w:h="16838"/><w:pgMar w:top="1273" w:right="1273" w:bottom="1273" w:left="1273" w:header="708" w:footer="708" w:gutter="0"/></w:sectPr></w:body></w:document>`},
		{"word/_rels/document.xml.rels", "", rels(w.links...)},
		{"word/styles.xml", word + "styles", wordStyles()},
		{"word/numbering.xml", word + "numbering", numbering(w.nums.String())},
		{"word/settings.xml", word + "settings", `<w:settings ` + wordNS + `><w:compat><w:compatSetting w:name="compatibilityMode" w:uri="http://schemas.microsoft.com/office/word" w:val="15"/></w:compat></w:settings>`},
		{"word/footer1.xml", word + "footer", `<w:ftr ` + wordNS + `><w:p><w:pPr><w:jc w:val="center"/></w:pPr><w:r><w:fldChar w:fldCharType="begin"/></w:r><w:r><w:instrText xml:space="preserve"> PAGE </w:instrText></w:r><w:r><w:fldChar w:fldCharType="separate"/></w:r><w:r><w:t>1</w:t></w:r><w:r><w:fldChar w:fldCharType="end"/></w:r></w:p></w:ftr>`},
	}, w.media.parts...))
}

func (w *word) block(b block) {
	level := min(b.level, 8)
	props := ""
	switch {
	case b.kind == table:
		w.table(b)
		return
	case b.kind == heading:
		props = fmt.Sprintf(`<w:pStyle w:val="Heading%d"/>`, b.level)
	case b.kind == rule:
		props = `<w:pBdr><w:bottom w:val="single" w:sz="6" w:space="1" w:color="B9C5DD"/></w:pBdr>`
	case b.kind == code:
		props = `<w:pStyle w:val="Code"/>`
		if b.inList {
			props += indent(level)
		}
	case b.kind == item:
		num := 1
		if b.list > 0 {
			num = b.list + 1
			if !w.seen[b.list] {
				w.seen[b.list] = true
				fmt.Fprintf(&w.nums, `<w:num w:numId="%d"><w:abstractNumId w:val="1"/><w:lvlOverride w:ilvl="%d"><w:startOverride w:val="%d"/></w:lvlOverride></w:num>`, num, level, b.number)
			}
		}
		props = fmt.Sprintf(`<w:pStyle w:val="ListParagraph"/><w:numPr><w:ilvl w:val="%d"/><w:numId w:val="%d"/></w:numPr>`, level, num)
	case b.inList:
		props = `<w:pStyle w:val="ListParagraph"/>` + indent(level)
	case b.quote:
		props = `<w:pStyle w:val="Quote"/>`
	}
	runs := b.runs
	if b.kind == code {
		for i, line := range strings.Split(b.text, "\n") {
			if i > 0 {
				runs = append(runs, run{br: true})
			}
			runs = append(runs, run{text: line})
		}
	}
	text := ""
	if b.kind == picture {
		text = w.picture(b.runs[0])
	} else {
		text = w.runs(runs)
	}
	w.b.WriteString("<w:p><w:pPr>" + props + "</w:pPr>" + text + "</w:p>")
}

func (w *word) picture(r run) string {
	w.links = append(w.links, [2]string{"image", "media/" + w.media.name(r.pic)})
	w.drawn++
	wide, high := r.pic.fit(pageWide*635, 7600000)
	return fmt.Sprintf(`<w:r><w:drawing><wp:inline xmlns:wp="http://schemas.openxmlformats.org/drawingml/2006/wordprocessingDrawing" distT="0" distB="0" distL="0" distR="0"><wp:extent cx="%[1]d" cy="%[2]d"/><wp:docPr id="%[3]d" name="Görsel %[3]d" descr="%[4]s"/><a:graphic xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"><a:graphicData uri="http://schemas.openxmlformats.org/drawingml/2006/picture"><pic:pic xmlns:pic="http://schemas.openxmlformats.org/drawingml/2006/picture"><pic:nvPicPr><pic:cNvPr id="%[3]d" name="Görsel %[3]d"/><pic:cNvPicPr/></pic:nvPicPr><pic:blipFill><a:blip r:embed="rId%[5]d"/><a:stretch><a:fillRect/></a:stretch></pic:blipFill><pic:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="%[1]d" cy="%[2]d"/></a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom></pic:spPr></pic:pic></a:graphicData></a:graphic></wp:inline></w:drawing></w:r>`,
		wide, high, w.drawn, esc(r.text), len(w.links))
}

func indent(level int) string { return fmt.Sprintf(`<w:ind w:left="%d"/>`, 720+level*360) }

func (w *word) runs(runs []run) string {
	var b strings.Builder
	for _, r := range runs {
		if r.br {
			b.WriteString("<w:r><w:br/></w:r>")
			continue
		}
		props := ""
		if r.link != "" {
			props += `<w:rStyle w:val="Hyperlink"/>`
		} else if r.code {
			props += `<w:rStyle w:val="InlineCode"/>`
		}
		if r.bold {
			props += "<w:b/>"
		}
		if r.italic {
			props += "<w:i/>"
		}
		if r.strike {
			props += "<w:strike/>"
		}
		text := "<w:r><w:rPr>" + props + `</w:rPr><w:t xml:space="preserve">` + esc(r.text) + "</w:t></w:r>"
		if r.link != "" {
			w.links = append(w.links, [2]string{"hyperlink", r.link})
			text = `<w:hyperlink r:id="rId` + itoa(len(w.links)) + `">` + text + "</w:hyperlink>"
		}
		b.WriteString(text)
	}
	return b.String()
}

// widths sütunlara en uzun hücreleriyle orantılı yer verir.
func widths(b block, total int) []int {
	weight, sum := make([]int, b.columns), 0
	for _, row := range b.rows {
		for i, c := range row {
			weight[i] = max(weight[i], min(max(length(c.runs), 6), 40))
		}
	}
	for _, n := range weight {
		sum += n
	}
	for i := range weight {
		weight[i] = total * weight[i] / max(sum, 1)
	}
	return weight
}

func (w *word) table(b block) {
	size := widths(b, pageWide)
	w.b.WriteString(`<w:tbl><w:tblPr><w:tblStyle w:val="TableGrid"/><w:tblW w:w="5000" w:type="pct"/></w:tblPr><w:tblGrid>`)
	for _, n := range size {
		fmt.Fprintf(&w.b, `<w:gridCol w:w="%d"/>`, n)
	}
	w.b.WriteString("</w:tblGrid>")
	for i, row := range b.rows {
		w.b.WriteString("<w:tr><w:trPr><w:cantSplit/>")
		if i == 0 {
			w.b.WriteString("<w:tblHeader/>")
		}
		w.b.WriteString("</w:trPr>")
		for j, c := range row {
			shade, align := "", ""
			if i == 0 {
				shade = `<w:shd w:val="clear" w:color="auto" w:fill="E6EDF8"/>`
				for k := range c.runs {
					c.runs[k].bold = true
				}
			}
			if c.align != "" {
				align = `<w:jc w:val="` + c.align + `"/>`
			}
			fmt.Fprintf(&w.b, `<w:tc><w:tcPr><w:tcW w:w="%d" w:type="dxa"/>%s</w:tcPr><w:p><w:pPr><w:spacing w:before="40" w:after="40"/>%s</w:pPr>%s</w:p></w:tc>`, size[j], shade, align, w.runs(c.runs))
		}
		w.b.WriteString("</w:tr>")
	}
	// Ardından boşluk gerekir: art arda iki tablo Word'de birleşir.
	w.b.WriteString(`</w:tbl><w:p><w:pPr><w:spacing w:after="0" w:line="160" w:lineRule="exact"/></w:pPr></w:p>`)
}

func numbering(nums string) string {
	var b strings.Builder
	b.WriteString(`<w:numbering ` + wordNS + `>`)
	for kind := range 2 {
		fmt.Fprintf(&b, `<w:abstractNum w:abstractNumId="%d"><w:multiLevelType w:val="hybridMultilevel"/>`, kind)
		for level := range 9 {
			format, text := "bullet", []string{"•", "◦", "▪"}[level%3]
			if kind == 1 {
				format, text = []string{"decimal", "lowerLetter", "lowerRoman"}[level%3], fmt.Sprintf("%%%d.", level+1)
			}
			fmt.Fprintf(&b, `<w:lvl w:ilvl="%d"><w:start w:val="1"/><w:numFmt w:val="%s"/><w:lvlText w:val="%s"/><w:lvlJc w:val="left"/><w:pPr><w:ind w:left="%d" w:hanging="360"/></w:pPr></w:lvl>`, level, format, text, 720+level*360)
		}
		b.WriteString("</w:abstractNum>")
	}
	return b.String() + `<w:num w:numId="1"><w:abstractNumId w:val="0"/></w:num>` + nums + "</w:numbering>"
}

func wordStyles() string {
	style := func(id, name, props, text string) string {
		return `<w:style w:type="paragraph" w:styleId="` + id + `"><w:name w:val="` + name + `"/><w:basedOn w:val="Normal"/><w:qFormat/><w:pPr>` + props + `</w:pPr><w:rPr>` + text + `</w:rPr></w:style>`
	}
	s := `<w:styles ` + wordNS + `><w:docDefaults><w:rPrDefault><w:rPr><w:rFonts w:ascii="Calibri" w:hAnsi="Calibri" w:eastAsia="Calibri" w:cs="Calibri"/><w:sz w:val="22"/><w:szCs w:val="22"/><w:lang w:val="tr-TR"/></w:rPr></w:rPrDefault><w:pPrDefault><w:pPr><w:spacing w:after="140" w:line="276" w:lineRule="auto"/></w:pPr></w:pPrDefault></w:docDefaults>` +
		`<w:style w:type="paragraph" w:default="1" w:styleId="Normal"><w:name w:val="Normal"/><w:qFormat/></w:style>`
	for i, size := range []int{40, 30, 25, 22, 22, 22} {
		s += style("Heading"+itoa(i+1), "heading "+itoa(i+1), fmt.Sprintf(`<w:keepNext/><w:spacing w:before="%d" w:after="100"/><w:outlineLvl w:val="%d"/>`, 320-i*40, i), fmt.Sprintf(`<w:b/><w:color w:val="1D2F7F"/><w:sz w:val="%d"/>`, size))
	}
	return s + style("ListParagraph", "List Paragraph", `<w:spacing w:after="60"/><w:ind w:left="720"/>`, "") +
		style("Quote", "Quote", `<w:pBdr><w:left w:val="single" w:sz="18" w:space="8" w:color="9FB3D9"/></w:pBdr><w:ind w:left="240"/>`, `<w:color w:val="454B66"/>`) +
		style("Code", "Code", `<w:shd w:val="clear" w:color="auto" w:fill="EEF3FA"/><w:spacing w:line="240" w:lineRule="auto"/>`, `<w:rFonts w:ascii="Consolas" w:hAnsi="Consolas" w:cs="Consolas"/><w:sz w:val="19"/>`) +
		`<w:style w:type="character" w:styleId="InlineCode"><w:name w:val="Inline Code"/><w:rPr><w:rFonts w:ascii="Consolas" w:hAnsi="Consolas" w:cs="Consolas"/><w:sz w:val="20"/></w:rPr></w:style>` +
		`<w:style w:type="character" w:styleId="Hyperlink"><w:name w:val="Hyperlink"/><w:rPr><w:color w:val="0F6F66"/><w:u w:val="single"/></w:rPr></w:style>` +
		`<w:style w:type="table" w:default="1" w:styleId="TableNormal"><w:name w:val="Normal Table"/><w:tblPr><w:tblInd w:w="0" w:type="dxa"/><w:tblCellMar><w:top w:w="0" w:type="dxa"/><w:left w:w="108" w:type="dxa"/><w:bottom w:w="0" w:type="dxa"/><w:right w:w="108" w:type="dxa"/></w:tblCellMar></w:tblPr></w:style>` +
		`<w:style w:type="table" w:styleId="TableGrid"><w:name w:val="Table Grid"/><w:basedOn w:val="TableNormal"/><w:tblPr><w:tblBorders>` + borders() + `</w:tblBorders></w:tblPr></w:style></w:styles>`
}

func borders() (s string) {
	for _, side := range []string{"top", "left", "bottom", "right", "insideH", "insideV"} {
		s += `<w:` + side + ` w:val="single" w:sz="4" w:space="0" w:color="B9C5DD"/>`
	}
	return s
}

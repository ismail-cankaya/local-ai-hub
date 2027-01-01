package export

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
)

const (
	slideNS   = `xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:r="` + office + `" xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main"`
	slideWide = 10515600
	bodyTop   = 1600200
	bodyHigh  = 4600000

	lineRoom  = 78 // 20 puntoda satıra sığan karakter
	slideRoom = 11 // satır
	codeRoom  = 100
	codeLines = 15
	rowRoom   = 11 // başlık dahil tablo satırı

	halfWide = 5100000 // görselin yanında kalan yazı alanı
	halfRoom = 36
)

type slide struct {
	title  []run
	first  bool // başlık slaydı
	blocks []block
	pic    *run
	half   int // görselin yanında dar alanda kaplanan satır
	notes  []string
}

// Slides metni .pptx yapar: ilk başlık açılış slaydıdır, sonraki her büyük başlık yeni slayt açar, sığmayan bölünür.
func Slides(title, source string, find Pictures) ([]byte, error) {
	list := layout(title, parse(source, find))
	const deck = "officedocument.presentationml."
	refs := [][2]string{{"slideMaster", "slideMasters/slideMaster1.xml"}, {"theme", "theme/theme1.xml"}}
	ids := ""
	var parts []part
	pictures := media{dir: "ppt/"}
	spoken := slices.ContainsFunc(list, func(s slide) bool { return len(s.notes) > 0 })
	for i, s := range list {
		name := "slide" + itoa(i+1) + ".xml"
		refs = append(refs, [2]string{"slide", "slides/" + name})
		ids += fmt.Sprintf(`<p:sldId id="%d" r:id="rId%d"/>`, 256+i, len(refs))
		body, links := s.xml(&pictures)
		if len(s.notes) > 0 {
			links = append(links, [2]string{"notesSlide", "../notesSlides/notesS" + name[1:]})
			parts = append(parts, part{"ppt/notesSlides/notesS" + name[1:], deck + "notesSlide", s.notesXML()},
				part{"ppt/notesSlides/_rels/notesS" + name[1:] + ".rels", "", rels([2]string{"notesMaster", "../notesMasters/notesMaster1.xml"}, [2]string{"slide", "../slides/" + name})})
		}
		parts = append(parts, part{"ppt/slides/" + name, deck + "slide", body}, part{"ppt/slides/_rels/" + name + ".rels", "", rels(links...)})
	}
	notes := ""
	if spoken {
		refs = append(refs, [2]string{"notesMaster", "notesMasters/notesMaster1.xml"})
		notes = `<p:notesMasterIdLst><p:notesMasterId r:id="rId` + itoa(len(refs)) + `"/></p:notesMasterIdLst>`
		parts = append(parts, part{"ppt/notesMasters/notesMaster1.xml", deck + "notesMaster", notesMaster()},
			part{"ppt/notesMasters/_rels/notesMaster1.xml.rels", "", rels([2]string{"theme", "../theme/theme2.xml"})},
			part{"ppt/theme/theme2.xml", "officedocument.theme", theme})
	}
	parts = append(parts, pictures.parts...)
	return pack(append([]part{
		{"_rels/.rels", "", rels([2]string{"officeDocument", "ppt/presentation.xml"}, [2]string{"core", "docProps/core.xml"})},
		core(title),
		{"ppt/presentation.xml", deck + "presentation.main", `<p:presentation ` + slideNS + `><p:sldMasterIdLst><p:sldMasterId id="2147483648" r:id="rId1"/></p:sldMasterIdLst>` + notes + `<p:sldIdLst>` + ids + `</p:sldIdLst><p:sldSz cx="12192000" cy="6858000"/><p:notesSz cx="6858000" cy="9144000"/></p:presentation>`},
		{"ppt/_rels/presentation.xml.rels", "", rels(refs...)},
		{"ppt/theme/theme1.xml", "officedocument.theme", theme},
		{"ppt/slideMasters/slideMaster1.xml", deck + "slideMaster", master()},
		{"ppt/slideMasters/_rels/slideMaster1.xml.rels", "", rels([2]string{"slideLayout", "../slideLayouts/slideLayout1.xml"}, [2]string{"slideLayout", "../slideLayouts/slideLayout2.xml"}, [2]string{"theme", "../theme/theme1.xml"})},
		{"ppt/slideLayouts/slideLayout1.xml", deck + "slideLayout", layoutXML("title", "Başlık", shape(2, "ctrTitle", "", box(838200, 1700000, slideWide, 1700000), `<a:bodyPr anchor="b"/>`, "")+shape(3, "subTitle", "1", box(838200, 3600000, slideWide, 1500000), "<a:bodyPr/>", ""))},
		{"ppt/slideLayouts/_rels/slideLayout1.xml.rels", "", rels([2]string{"slideMaster", "../slideMasters/slideMaster1.xml"})},
		{"ppt/slideLayouts/slideLayout2.xml", deck + "slideLayout", layoutXML("obj", "Başlık ve içerik", shape(2, "title", "", "", "<a:bodyPr/>", "")+shape(3, "body", "1", "", "<a:bodyPr/>", ""))},
		{"ppt/slideLayouts/_rels/slideLayout2.xml.rels", "", rels([2]string{"slideMaster", "../slideMasters/slideMaster1.xml"})},
	}, parts...))
}

func layout(title string, blocks []block) (out []slide) {
	first := slide{title: []run{{text: title}}, first: true}
	if len(blocks) > 0 && blocks[0].kind == heading && blocks[0].level == 1 && len(blocks[0].runs) > 0 {
		first.title, blocks = blocks[0].runs, blocks[1:]
	}
	top := 2 // slayt açan başlık düzeyi
	if !slices.ContainsFunc(blocks, func(b block) bool { return b.kind == heading && b.level <= 2 }) {
		top = 3
	}
	opens := func(b block) bool { return b.kind == heading && b.level <= top }
	if len(blocks) > 0 && blocks[0].kind == paragraph && !blocks[0].note && length(blocks[0].runs) <= 200 && (len(blocks) == 1 || opens(blocks[1]) || blocks[1].note) {
		first.blocks, blocks = blocks[:1], blocks[1:]
	}
	out = append(out, first)
	title2, room := first.title, 0
	add := func(b block, lines int, alone bool) {
		if last := &out[len(out)-1]; last.first || lines > room || alone && (len(last.blocks) > 0 || last.pic != nil) {
			out = append(out, slide{title: title2})
			room = slideRoom
		}
		last := &out[len(out)-1]
		last.blocks = append(last.blocks, b)
		room -= lines
		if alone {
			room = 0
		}
	}
	for _, b := range blocks {
		switch {
		case b.note:
			last := &out[len(out)-1]
			last.notes = append(last.notes, noteText(b)...)
		case b.kind == picture:
			if last := &out[len(out)-1]; last.first || last.pic != nil || last.half > slideRoom || slices.ContainsFunc(last.blocks, func(b block) bool { return b.kind == table || b.kind == code }) {
				out = append(out, slide{title: title2})
				room = slideRoom
			}
			out[len(out)-1].pic = &b.runs[0]
		case opens(b):
			title2, room = b.runs, slideRoom
			out = append(out, slide{title: title2})
		case b.kind == rule:
		case b.kind == table:
			for _, piece := range splitTable(b) {
				add(piece, 1, true)
			}
		case b.kind == code:
			for lines := range slices.Chunk(wrap(b.text, codeRoom), codeLines) {
				b.text = strings.Join(lines, "\n")
				add(b, 1, true)
			}
		default:
			width := lineRoom - 5*min(b.level, 4)
			for i, piece := range splitRuns(b.runs, width*(slideRoom-1)) {
				part := b
				part.runs = piece
				if i > 0 && part.kind == item {
					part.kind, part.inList = paragraph, true
				}
				narrow := lines(piece, halfRoom-3*min(b.level, 4))
				if last := &out[len(out)-1]; last.pic != nil && last.half+narrow > slideRoom {
					room = 0 // görselin yanına sığmaz
				}
				add(part, lines(piece, width), false)
				out[len(out)-1].half += narrow
			}
		}
	}
	return out
}

func lines(runs []run, width int) int {
	n, used := 1, 0
	for _, r := range runs {
		if r.br {
			n, used = n+1, 0
			continue
		}
		used += utf8.RuneCountInString(r.text)
		n, used = n+used/width, used%width
	}
	return n
}

func wrap(text string, width int) (out []string) {
	for line := range strings.SplitSeq(text, "\n") {
		for utf8.RuneCountInString(line) > width {
			r := []rune(line)
			out, line = append(out, string(r[:width])), string(r[width:])
		}
		out = append(out, line)
	}
	return out
}

// splitRuns yazıyı sözcük arasından en çok limit karakterlik parçalara böler.
func splitRuns(runs []run, limit int) (out [][]run) {
	var now []run
	used := 0
	for _, r := range runs {
		text := []rune(r.text)
		for used+len(text) > limit {
			cut := limit - used
			for i := cut; i > 0; i-- {
				if text[i-1] == ' ' {
					cut = i
					break
				}
			}
			r.text = string(text[:cut])
			out = append(out, append(now, r))
			now, used, text = nil, 0, text[cut:]
		}
		if r.text = string(text); r.text != "" || r.br {
			now, used = append(now, r), used+len(text)
		}
	}
	return append(out, now)
}

func cellLines(b block, row []cell) (n int) {
	size := widths(b, 100)
	for i, c := range row {
		n = max(n, lines(c.runs, max(size[i]*120/100, 4)))
	}
	return n
}

func splitTable(b block) (out []block) {
	if len(b.rows) == 0 {
		return nil
	}
	head := cellLines(b, b.rows[0])
	piece, room := b, rowRoom-head
	piece.rows = b.rows[:1:1]
	for _, row := range b.rows[1:] {
		need := cellLines(b, row)
		if need > room && len(piece.rows) > 1 {
			out = append(out, piece)
			piece.rows, room = b.rows[:1:1], rowRoom-head
		}
		piece.rows, room = append(piece.rows, row), room-need
	}
	return append(out, piece)
}

// noteText bloğu notlara düz yazı olarak geçirir.
func noteText(b block) []string {
	switch b.kind {
	case code:
		return strings.Split(b.text, "\n")
	case table:
		var out []string
		for _, row := range b.rows {
			cells := make([]string, len(row))
			for i, c := range row {
				cells[i] = flat(c.runs)
			}
			out = append(out, strings.Join(cells, " | "))
		}
		return out
	}
	text := noteStart.ReplaceAllString(flat(b.runs), "")
	if b.kind == item {
		mark := "• "
		if b.list > 0 {
			mark = itoa(b.number) + ". "
		}
		text = mark + text
	}
	if strings.TrimSpace(text) == "" {
		return nil
	}
	return []string{text}
}

func (s slide) notesXML() string {
	body := ""
	for _, line := range s.notes {
		body += `<a:p><a:r><a:rPr lang="tr-TR"/><a:t>` + esc(line) + `</a:t></a:r></a:p>`
	}
	return `<p:notes ` + slideNS + `><p:cSld><p:spTree>` + group + slideImage("") + shape(3, "body", "1", "", "<a:bodyPr/>", body) + `</p:spTree></p:cSld><p:clrMapOvr><a:masterClrMapping/></p:clrMapOvr></p:notes>`
}

// slideImage not sayfasındaki küçük slayttır.
func slideImage(place string) string {
	return `<p:sp><p:nvSpPr><p:cNvPr id="2" name="Slayt"/><p:cNvSpPr><a:spLocks noGrp="1" noRot="1" noChangeAspect="1"/></p:cNvSpPr><p:nvPr><p:ph type="sldImg"/></p:nvPr></p:nvSpPr><p:spPr>` + place + `</p:spPr></p:sp>`
}

func notesMaster() string {
	rect := `<a:prstGeom prst="rect"><a:avLst/></a:prstGeom>`
	return `<p:notesMaster ` + slideNS + `><p:cSld><p:bg><p:bgPr><a:solidFill><a:schemeClr val="bg1"/></a:solidFill><a:effectLst/></p:bgPr></p:bg><p:spTree>` + group +
		slideImage(box(685800, 1143000, 5486400, 3086100)+rect) + shape(3, "body", "1", box(685800, 4400550, 5486400, 3600450)+rect, "<a:bodyPr/>", "") +
		`</p:spTree></p:cSld>` + colorMap + `<p:notesStyle><a:lvl1pPr marL="0" algn="l"><a:defRPr sz="1200"><a:solidFill><a:schemeClr val="tx1"/></a:solidFill><a:latin typeface="+mn-lt"/></a:defRPr></a:lvl1pPr></p:notesStyle></p:notesMaster>`
}

func (s slide) pictureXML(id int, beside bool) string {
	left, wide := 838200, slideWide
	if beside {
		left, wide = 838200+halfWide+200000, slideWide-halfWide-200000
	}
	w, h := s.pic.pic.fit(wide, bodyHigh)
	return fmt.Sprintf(`<p:pic><p:nvPicPr><p:cNvPr id="5" name="Görsel" descr="%s"/><p:cNvPicPr><a:picLocks noChangeAspect="1"/></p:cNvPicPr><p:nvPr/></p:nvPicPr><p:blipFill><a:blip r:embed="rId%d"/><a:stretch><a:fillRect/></a:stretch></p:blipFill><p:spPr>%s<a:prstGeom prst="rect"><a:avLst/></a:prstGeom></p:spPr></p:pic>`,
		esc(s.pic.text), id, box(left+(wide-w)/2, bodyTop+(bodyHigh-h)/2, w, h))
}

func (s slide) xml(pictures *media) (string, [][2]string) {
	links := [][2]string{{"slideLayout", "../slideLayouts/slideLayout2.xml"}}
	kind, sub := "title", "body"
	if s.first {
		links[0][1], kind, sub = "../slideLayouts/slideLayout1.xml", "ctrTitle", "subTitle"
	}
	text := func(runs []run, size int) string { return slideRuns(runs, size, &links) }
	shapes, body := shape(2, kind, "", "", "<a:bodyPr/>", "<a:p>"+text(s.title, 0)+"</a:p>"), ""
	for _, b := range s.blocks {
		switch b.kind {
		case table:
			shapes += tableXML(b, text)
		case code:
			shapes += `<p:sp><p:nvSpPr><p:cNvPr id="4" name="Kod"/><p:cNvSpPr txBox="1"/><p:nvPr/></p:nvSpPr><p:spPr>` + box(838200, bodyTop, slideWide, 160000+215000*(strings.Count(b.text, "\n")+1)) + `<a:prstGeom prst="rect"><a:avLst/></a:prstGeom><a:solidFill><a:srgbClr val="EEF3FA"/></a:solidFill></p:spPr><p:txBody><a:bodyPr wrap="square"/><a:lstStyle/>`
			for line := range strings.SplitSeq(b.text, "\n") {
				shapes += "<a:p>" + text([]run{{text: line, code: true}}, 1400) + "</a:p>"
			}
			shapes += "</p:txBody></p:sp>"
		default:
			level := min(b.level, 4)
			props := `<a:pPr marL="0" indent="0"><a:buNone/></a:pPr>`
			runs := slices.Clone(b.runs)
			switch {
			case b.kind == heading:
				for i := range runs {
					runs[i].bold = true
				}
			case b.kind == item && b.list > 0:
				props = fmt.Sprintf(`<a:pPr marL="%d" indent="-342900" lvl="%d"><a:buFont typeface="+mj-lt"/><a:buAutoNum type="arabicPeriod" startAt="%d"/></a:pPr>`, 342900+level*342900, level, min(max(b.number, 1), 32767))
			case b.kind == item:
				props = fmt.Sprintf(`<a:pPr lvl="%d"/>`, level)
			case b.inList:
				props = fmt.Sprintf(`<a:pPr marL="%d" indent="0" lvl="%d"><a:buNone/></a:pPr>`, 342900+level*342900, level)
			}
			body += "<a:p>" + props + text(runs, 0) + "</a:p>"
		}
	}
	if body != "" {
		place := ""
		if s.pic != nil {
			place = box(838200, bodyTop, halfWide, bodyHigh)
		}
		shapes += shape(3, sub, "1", place, "<a:bodyPr><a:normAutofit/></a:bodyPr>", body)
	}
	if s.pic != nil {
		links = append(links, [2]string{"image", "../media/" + pictures.name(s.pic.pic)})
		shapes += s.pictureXML(len(links), body != "")
	}
	return `<p:sld ` + slideNS + `><p:cSld><p:spTree>` + group + shapes + `</p:spTree></p:cSld><p:clrMapOvr><a:masterClrMapping/></p:clrMapOvr></p:sld>`, links
}

func slideRuns(runs []run, size int, links *[][2]string) string {
	var b strings.Builder
	for _, r := range runs {
		if r.br {
			b.WriteString("<a:br/>")
			continue
		}
		props := `<a:rPr lang="tr-TR"`
		if size > 0 {
			props += fmt.Sprintf(` sz="%d"`, size)
		}
		if r.bold {
			props += ` b="1"`
		}
		if r.italic {
			props += ` i="1"`
		}
		if r.strike {
			props += ` strike="sngStrike"`
		}
		props += ">"
		if r.code {
			props += `<a:latin typeface="Consolas"/>`
		}
		if r.link != "" {
			*links = append(*links, [2]string{"hyperlink", r.link})
			props += `<a:hlinkClick r:id="rId` + itoa(len(*links)) + `"/>`
		}
		b.WriteString("<a:r>" + props + "</a:rPr><a:t>" + esc(r.text) + "</a:t></a:r>")
	}
	return b.String()
}

func tableXML(b block, text func([]run, int) string) string {
	const row = 380000
	s := `<p:graphicFrame><p:nvGraphicFramePr><p:cNvPr id="4" name="Tablo"/><p:cNvGraphicFramePr><a:graphicFrameLocks noGrp="1"/></p:cNvGraphicFramePr><p:nvPr/></p:nvGraphicFramePr>` +
		fmt.Sprintf(`<p:xfrm><a:off x="838200" y="%d"/><a:ext cx="%d" cy="%d"/></p:xfrm>`, bodyTop, slideWide, row*len(b.rows)) +
		`<a:graphic><a:graphicData uri="http://schemas.openxmlformats.org/drawingml/2006/table"><a:tbl><a:tblPr firstRow="1"/><a:tblGrid>`
	for _, n := range widths(b, slideWide) {
		s += fmt.Sprintf(`<a:gridCol w="%d"/>`, n)
	}
	s += "</a:tblGrid>"
	line := ""
	for _, side := range []string{"lnL", "lnR", "lnT", "lnB"} {
		line += `<a:` + side + ` w="9525"><a:solidFill><a:srgbClr val="B9C5DD"/></a:solidFill></a:` + side + `>`
	}
	for i, cells := range b.rows {
		s += fmt.Sprintf(`<a:tr h="%d">`, row)
		for _, c := range cells {
			fill, align := "FFFFFF", map[string]string{"right": "r", "center": "ctr"}[c.align]
			runs := slices.Clone(c.runs)
			if i == 0 {
				fill = "E6EDF8"
				for k := range runs {
					runs[k].bold = true
				}
			}
			if align == "" {
				align = "l"
			}
			s += `<a:tc><a:txBody><a:bodyPr/><a:lstStyle/><a:p><a:pPr algn="` + align + `"/>` + text(runs, 1400) + `</a:p></a:txBody><a:tcPr>` + line + `<a:solidFill><a:srgbClr val="` + fill + `"/></a:solidFill></a:tcPr></a:tc>`
		}
		s += "</a:tr>"
	}
	return s + "</a:tbl></a:graphicData></a:graphic></p:graphicFrame>"
}

const group = `<p:nvGrpSpPr><p:cNvPr id="1" name=""/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr><p:grpSpPr/>`

func box(x, y, w, h int) string {
	return fmt.Sprintf(`<a:xfrm><a:off x="%d" y="%d"/><a:ext cx="%d" cy="%d"/></a:xfrm>`, x, y, w, h)
}

func shape(id int, kind, index, place, body, text string) string {
	if index != "" {
		index = ` idx="` + index + `"`
	}
	if text == "" {
		text = "<a:p/>"
	}
	return fmt.Sprintf(`<p:sp><p:nvSpPr><p:cNvPr id="%d" name="Alan %d"/><p:cNvSpPr><a:spLocks noGrp="1"/></p:cNvSpPr><p:nvPr><p:ph type="%s"%s/></p:nvPr></p:nvSpPr><p:spPr>%s</p:spPr><p:txBody>%s<a:lstStyle/>%s</p:txBody></p:sp>`, id, id, kind, index, place, body, text)
}

func layoutXML(kind, name, shapes string) string {
	return `<p:sldLayout ` + slideNS + ` type="` + kind + `"><p:cSld name="` + name + `"><p:spTree>` + group + shapes + `</p:spTree></p:cSld><p:clrMapOvr><a:masterClrMapping/></p:clrMapOvr></p:sldLayout>`
}

const colorMap = `<p:clrMap bg1="lt1" tx1="dk1" bg2="lt2" tx2="dk2" accent1="accent1" accent2="accent2" accent3="accent3" accent4="accent4" accent5="accent5" accent6="accent6" hlink="hlink" folHlink="folHlink"/>`

func master() string {
	body := ""
	for i := range 9 {
		body += fmt.Sprintf(`<a:lvl%dpPr marL="%d" indent="-342900"><a:lnSpc><a:spcPct val="100000"/></a:lnSpc><a:spcBef><a:spcPts val="600"/></a:spcBef><a:buFont typeface="Arial"/><a:buChar char="•"/><a:defRPr sz="%d"><a:solidFill><a:schemeClr val="tx1"/></a:solidFill><a:latin typeface="+mn-lt"/></a:defRPr></a:lvl%dpPr>`, i+1, 342900+i*342900, max(2000-i*200, 1400), i+1)
	}
	return `<p:sldMaster ` + slideNS + `><p:cSld><p:bg><p:bgPr><a:solidFill><a:schemeClr val="bg1"/></a:solidFill><a:effectLst/></p:bgPr></p:bg><p:spTree>` + group +
		shape(2, "title", "", box(838200, 420000, slideWide, 1000000)+`<a:prstGeom prst="rect"><a:avLst/></a:prstGeom>`, `<a:bodyPr anchor="ctr"><a:normAutofit/></a:bodyPr>`, "") +
		shape(3, "body", "1", box(838200, bodyTop, slideWide, bodyHigh)+`<a:prstGeom prst="rect"><a:avLst/></a:prstGeom>`, `<a:bodyPr><a:normAutofit/></a:bodyPr>`, "") +
		`</p:spTree></p:cSld>` + colorMap +
		`<p:sldLayoutIdLst><p:sldLayoutId id="2147483649" r:id="rId1"/><p:sldLayoutId id="2147483650" r:id="rId2"/></p:sldLayoutIdLst>` +
		`<p:txStyles><p:titleStyle><a:lvl1pPr algn="l"><a:defRPr sz="3200" b="1"><a:solidFill><a:schemeClr val="tx2"/></a:solidFill><a:latin typeface="+mj-lt"/></a:defRPr></a:lvl1pPr></p:titleStyle><p:bodyStyle>` + body + `</p:bodyStyle><p:otherStyle/></p:txStyles></p:sldMaster>`
}

var theme = func() string {
	colors := ""
	for _, c := range [][2]string{{"dk1", "1B1F33"}, {"lt1", "FFFFFF"}, {"dk2", "1D2F7F"}, {"lt2", "F4F8FB"}, {"accent1", "1D2F7F"}, {"accent2", "148277"}, {"accent3", "9FB3D9"}, {"accent4", "B93A2B"}, {"accent5", "6B7390"}, {"accent6", "E0A030"}, {"hlink", "0F6F66"}, {"folHlink", "6B7390"}} {
		colors += `<a:` + c[0] + `><a:srgbClr val="` + c[1] + `"/></a:` + c[0] + `>`
	}
	font := func(tag string) string {
		return `<a:` + tag + `><a:latin typeface="Calibri"/><a:ea typeface=""/><a:cs typeface=""/></a:` + tag + `>`
	}
	fill := `<a:solidFill><a:schemeClr val="phClr"/></a:solidFill>`
	return `<a:theme xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" name="Yerel asistan"><a:themeElements><a:clrScheme name="Yerel asistan">` + colors + `</a:clrScheme><a:fontScheme name="Yerel asistan">` + font("majorFont") + font("minorFont") + `</a:fontScheme><a:fmtScheme name="Yerel asistan"><a:fillStyleLst>` + strings.Repeat(fill, 3) +
		`</a:fillStyleLst><a:lnStyleLst>` + strings.Repeat(`<a:ln w="9525">`+fill+`</a:ln>`, 3) + `</a:lnStyleLst><a:effectStyleLst>` + strings.Repeat(`<a:effectStyle><a:effectLst/></a:effectStyle>`, 3) + `</a:effectStyleLst><a:bgFillStyleLst>` + strings.Repeat(fill, 3) + `</a:bgFillStyleLst></a:fmtScheme></a:themeElements></a:theme>`
}()

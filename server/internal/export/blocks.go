// Package export Markdown metnini Word, sunum ve yazdırılacak sayfa yapar (ADR-0042).
package export

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	east "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/text"
)

var markdown = goldmark.New(goldmark.WithExtensions(extension.GFM))

type run struct {
	text                       string
	bold, italic, code, strike bool
	link                       string
	br                         bool
	pic                        *Picture // yazısı görselin açıklamasıdır
}

type cell struct {
	runs  []run
	align string // left, right ya da center
}

type kind int

const (
	paragraph kind = iota
	heading
	item // listedeki maddenin ilk paragrafı
	code
	table
	rule
	picture // tek görsel; runs açıklamasını taşır
)

type block struct {
	kind    kind
	level   int // başlık ya da liste derinliği
	runs    []run
	quote   bool
	note    bool // konuşmacı notu (ADR-0050)
	inList  bool // maddenin sonraki paragrafı
	list    int  // sıralı listenin numarası; işaretli listede 0
	number  int  // maddenin sırası
	text    string
	columns int
	rows    [][]cell
}

func parse(source string, find Pictures) []block {
	src := []byte(strings.ToValidUTF8(source, "\ufffd"))
	p := &parser{src: src, find: limited(find)}
	p.blocks(markdown.Parser().Parse(text.NewReader(src)), block{})
	return p.out
}

type parser struct {
	src   []byte
	out   []block
	lists int
	find  Pictures
}

func (p *parser) blocks(parent ast.Node, in block) {
	for n := parent.FirstChild(); n != nil; n = n.NextSibling() {
		b := in
		switch n := n.(type) {
		case *ast.Heading:
			b.kind, b.level, b.runs = heading, n.Level, p.runs(n, run{})
		case *ast.Paragraph, *ast.TextBlock:
			for _, piece := range apart(p.runs(n, run{})) {
				if b.kind, b.runs = paragraph, piece; len(piece) == 1 && piece[0].pic != nil {
					b.kind = picture
				}
				p.out = append(p.out, b)
			}
			continue
		case *ast.HTMLBlock:
			b.runs = []run{{text: p.html(n)}}
		case *ast.FencedCodeBlock, *ast.CodeBlock:
			b.kind, b.text = code, strings.TrimRight(strings.ReplaceAll(p.lines(n), "\t", "    "), "\n")
		case *ast.ThematicBreak:
			b.kind = rule
		case *ast.Blockquote:
			b.quote = true
			from := len(p.out)
			p.blocks(n, b)
			if from < len(p.out) && noteStart.MatchString(flat(p.out[from].runs)) {
				for i := from; i < len(p.out); i++ {
					p.out[i].note = true
				}
			}
			continue
		case *ast.List:
			p.list(n, in)
			continue
		case *east.Table:
			b.kind, b.columns = table, len(n.Alignments)
			for r := n.FirstChild(); r != nil; r = r.NextSibling() {
				var row []cell
				for c := r.FirstChild(); c != nil && len(row) < b.columns; c = c.NextSibling() {
					cell := cell{runs: p.runs(c, run{})}
					if a := n.Alignments[len(row)]; a != east.AlignNone {
						cell.align = a.String()
					}
					row = append(row, cell)
				}
				for len(row) < b.columns {
					row = append(row, cell{})
				}
				b.rows = append(b.rows, row)
			}
			if b.columns == 0 {
				continue
			}
		default:
			p.blocks(n, in)
			continue
		}
		p.out = append(p.out, b)
	}
}

func (p *parser) list(l *ast.List, in block) {
	depth, number, id := 0, l.Start, 0
	if in.inList {
		depth = in.level + 1
	}
	if l.IsOrdered() {
		p.lists++
		id = p.lists
	}
	for n := l.FirstChild(); n != nil; n = n.NextSibling() {
		from := len(p.out)
		p.blocks(n, block{inList: true, level: depth, quote: in.quote})
		if from < len(p.out) && p.out[from].kind == paragraph && p.out[from].level == depth {
			b := &p.out[from]
			b.kind, b.list, b.number = item, id, number
		}
		number++
	}
}

func (p *parser) lines(n ast.Node) string {
	var b strings.Builder
	for i := range n.Lines().Len() {
		s := n.Lines().At(i)
		b.Write(s.Value(p.src))
	}
	return b.String()
}

func (p *parser) html(n *ast.HTMLBlock) string {
	raw := p.lines(n)
	if n.HasClosure() {
		raw += string(n.ClosureLine.Value(p.src))
	}
	return strings.TrimSpace(raw)
}

func (p *parser) tag(n *ast.RawHTML) (raw string) {
	for i := range n.Segments.Len() {
		s := n.Segments.At(i)
		raw += string(s.Value(p.src))
	}
	return raw
}

func isBreak(tag string) bool { return strings.EqualFold(strings.Trim(tag, "</> "), "br") }

func (p *parser) runs(parent ast.Node, in run) (out []run) {
	add := func(r run) {
		if last := len(out) - 1; last >= 0 && !r.br && !out[last].br && r.pic == nil {
			prev := out[last]
			prev.text = r.text
			if prev == r {
				out[last].text += r.text
				return
			}
		}
		if r.text != "" || r.br || r.pic != nil {
			out = append(out, r)
		}
	}
	for n := parent.FirstChild(); n != nil; n = n.NextSibling() {
		r := in
		switch n := n.(type) {
		case *ast.Text:
			r.text = plain(n.Segment.Value(p.src), in.code)
			if n.SoftLineBreak() {
				r.text += " "
			}
			add(r)
			if n.HardLineBreak() {
				add(run{br: true})
			}
			continue
		case *ast.String:
			r.text = string(n.Value)
			add(r)
			continue
		case *ast.RawHTML:
			if r.text = p.tag(n); isBreak(r.text) {
				r = run{br: true}
			}
			add(r)
			continue
		case *ast.AutoLink:
			r.text, r.link = string(n.Label(p.src)), safe(string(n.URL(p.src)))
			add(r)
			continue
		case *east.TaskCheckBox:
			r.text = "☐ "
			if n.IsChecked {
				r.text = "☑ "
			}
			add(r)
			continue
		case *ast.Emphasis:
			r.bold, r.italic = r.bold || n.Level == 2, r.italic || n.Level == 1
		case *east.Strikethrough:
			r.strike = true
		case *ast.CodeSpan:
			r.code = true
		case *ast.Image:
			if pic := p.find(string(n.Destination)); pic != nil {
				r.text, r.pic = flat(p.runs(n, run{})), pic
				out = append(out, r)
				continue
			}
		case *ast.Link:
			r.link = safe(string(n.Destination))
		}
		for _, x := range p.runs(n, r) {
			add(x)
		}
	}
	return out
}

func length(runs []run) (n int) {
	for _, r := range runs {
		n += utf8.RuneCountInString(r.text)
	}
	return n
}

// safe yalnızca web ve posta bağlantılarını bırakır.
func safe(link string) string {
	for _, scheme := range []string{"http://", "https://", "mailto:"} {
		if strings.HasPrefix(strings.ToLower(link), scheme) {
			return link
		}
	}
	return ""
}

func esc(s string) string {
	var b strings.Builder
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

// noteStart sunumda slayta değil notlara yazılan alıntının başıdır.
var noteStart = regexp.MustCompile(`^(?i:konuşmacı notu|speaker notes?)\s*:\s*`)

func flat(runs []run) string {
	var b strings.Builder
	for _, r := range runs {
		if r.br {
			b.WriteString(" ")
		}
		b.WriteString(r.text)
	}
	return b.String()
}

// apart paragrafın görsellerini ayrı parçalara ayırır.
func apart(runs []run) (out [][]run) {
	from := 0
	for i, r := range runs {
		if r.pic == nil {
			continue
		}
		if strings.TrimSpace(flat(runs[from:i])) != "" {
			out = append(out, runs[from:i])
		}
		out, from = append(out, runs[i:i+1]), i+1
	}
	if from == 0 || strings.TrimSpace(flat(runs[from:])) != "" {
		out = append(out, runs[from:])
	}
	return out
}

type part struct{ name, kind, body string }

const declaration = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n"

// pack parçaları ve türlerini Office paketine yazar.
func pack(parts []part) ([]byte, error) {
	types := `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Default Extension="png" ContentType="image/png"/><Default Extension="jpeg" ContentType="image/jpeg"/>`
	for _, p := range parts {
		if p.kind != "" {
			types += `<Override PartName="/` + p.name + `" ContentType="application/vnd.openxmlformats-` + p.kind + `+xml"/>`
		}
	}
	var out bytes.Buffer
	z := zip.NewWriter(&out)
	for _, p := range append([]part{{"[Content_Types].xml", "", types + "</Types>"}}, parts...) {
		w, err := z.Create(p.name)
		if err == nil {
			if strings.HasSuffix(p.name, ".xml") || strings.HasSuffix(p.name, ".rels") {
				p.body = declaration + p.body
			}
			_, err = w.Write([]byte(p.body))
		}
		if err != nil {
			return nil, err
		}
	}
	err := z.Close()
	return out.Bytes(), err
}

const office = "http://schemas.openxmlformats.org/officeDocument/2006/relationships"

// rels ilişki dosyasıdır; sıradaki türler rId1'den başlar.
func rels(list ...[2]string) string {
	var b strings.Builder
	b.WriteString(`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`)
	for i, r := range list {
		id, mode, kind := "rId"+itoa(i+1), "", office+"/"+r[0]
		if r[0] == "hyperlink" {
			mode = ` TargetMode="External"`
		}
		if r[0] == "core" {
			kind = "http://schemas.openxmlformats.org/package/2006/relationships/metadata/core-properties"
		}
		b.WriteString(`<Relationship Id="` + id + `" Type="` + kind + `" Target="` + esc(r[1]) + `"` + mode + `/>`)
	}
	return b.String() + "</Relationships>"
}

func core(title string) part {
	return part{"docProps/core.xml", "package.core-properties", `<cp:coreProperties xmlns:cp="http://schemas.openxmlformats.org/package/2006/metadata/core-properties" xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:title>` + esc(title) + `</dc:title></cp:coreProperties>`}
}

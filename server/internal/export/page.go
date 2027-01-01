package export

import (
	"bytes"
	"encoding/base64"
	"html"
	"strconv"

	"github.com/yuin/goldmark/ast"
	gmtext "github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

func itoa(n int) string { return strconv.Itoa(n) }

// plain kaçış işaretlerini ve HTML adlarını çözer; kod içinde metin olduğu gibi kalır.
func plain(raw []byte, code bool) string {
	if code {
		return string(raw)
	}
	return html.UnescapeString(string(util.UnescapePunctuations(raw)))
}

const css = `@page{size:A4;margin:22mm 20mm}
body{font:11pt/1.5 "Segoe UI","Segoe UI Emoji",sans-serif;color:#1b1f33;margin:0;overflow-wrap:break-word;tab-size:4}
h1,h2,h3,h4,h5,h6{color:#1d2f7f;line-height:1.25;margin:1.3em 0 .5em;break-after:avoid}
h1{font-size:21pt;margin-top:0}h2{font-size:15pt}h3{font-size:12.5pt}h4,h5,h6{font-size:11pt}
p,ul,ol,blockquote,pre,table{margin:0 0 .8em}li>p{margin:0 0 .3em}
blockquote{border-left:3px solid #9fb3d9;margin-left:0;padding-left:12px;color:#454b66}
code,pre{font-family:Consolas,monospace;font-size:9.5pt}pre{background:#eef3fa;padding:9px 11px;white-space:pre-wrap;break-inside:avoid-page}
table{border-collapse:collapse;width:100%}th,td{border:1px solid #b9c5dd;padding:5px 8px;text-align:left;vertical-align:top}th{background:#e6edf8}tr{break-inside:avoid}
a{color:#0f6f66}hr{border:0;border-top:1px solid #b9c5dd;margin:1.4em 0}img{max-width:100%;max-height:230mm}`

// Page yazdırılacak sayfadır; betik çalıştırmaz, dışarıdan hiçbir şey yüklemez, ham HTML içermez.
func Page(title, source string, find Pictures) []byte {
	find = limited(find)
	src := []byte(source)
	doc := markdown.Parser().Parse(gmtext.NewReader(src))
	// Kullanıcının kendi görseli gömülür; ötekinin yerine açıklaması kalır, dışarıdan resim yüklenmez.
	var pictures []*ast.Image
	var tags []ast.Node // ham HTML yazı olarak görünür
	_ = ast.Walk(doc, func(n ast.Node, enter bool) (ast.WalkStatus, error) {
		if !enter {
			return ast.WalkContinue, nil
		}
		switch n := n.(type) {
		case *ast.Image:
			if pic := find(string(n.Destination)); pic != nil {
				n.Destination = []byte("data:image/" + pic.Kind + ";base64," + base64.StdEncoding.EncodeToString(pic.Data))
			} else {
				pictures = append(pictures, n)
			}
		case *ast.RawHTML, *ast.HTMLBlock:
			tags = append(tags, n)
		}
		return ast.WalkContinue, nil
	})
	for _, p := range pictures {
		for c := p.FirstChild(); c != nil; c = p.FirstChild() {
			p.Parent().InsertBefore(p.Parent(), p, c)
		}
		p.Parent().RemoveChild(p.Parent(), p)
	}
	p := &parser{src: src}
	for _, n := range tags {
		var shown ast.Node
		if n.Kind() == ast.KindHTMLBlock {
			text := ast.NewString([]byte(p.html(n.(*ast.HTMLBlock))))
			text.SetRaw(true)
			shown = ast.NewParagraph()
			shown.AppendChild(shown, text)
		} else {
			raw := p.tag(n.(*ast.RawHTML))
			text := ast.NewString([]byte(raw))
			text.SetRaw(true)
			if isBreak(raw) {
				text = ast.NewString([]byte("<br>"))
				text.SetCode(true) // kaçışsız yazılır
			}
			shown = text
		}
		n.Parent().ReplaceChild(n.Parent(), n, shown)
	}
	var b bytes.Buffer
	b.WriteString(`<!doctype html><html lang="tr"><meta charset="utf-8"><meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'; img-src data:"><title>` + html.EscapeString(title) + `</title><style>` + css + `</style><body>`)
	_ = markdown.Renderer().Render(&b, src, doc)
	return b.Bytes()
}

package websearch

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"syscall"
	"time"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
	"golang.org/x/net/html/charset"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/documents"
)

const (
	maxPageBytes = 3 << 20
	maxPageText  = 60_000 // karakter
)

var errPrivate = errors.New("yerel ya da özel adres açılmaz")

// special herkese açık görünen ama yerel ağa ya da başka bir adrese götürebilen aralıklardır:
// ortak adresler (Tailscale), ayrılmış bloklar ve içinde IPv4 taşıyan IPv6 önekleri.
var special = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("100.64.0.0/10"), netip.MustParsePrefix("192.0.0.0/24"), netip.MustParsePrefix("198.18.0.0/15"), netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("64:ff9b::/96"), netip.MustParsePrefix("64:ff9b:1::/48"), netip.MustParsePrefix("2002::/16"), netip.MustParsePrefix("2001::/32"),
}

func public(addr netip.Addr) bool {
	addr = addr.Unmap()
	return addr.IsGlobalUnicast() && !addr.IsPrivate() && !slices.ContainsFunc(special, func(p netip.Prefix) bool { return p.Contains(addr) })
}

// DialPublic yalnızca herkese açık adreslere bağlanır. Denetim, ad çözüldükten sonra bağlanılacak adrese yapılır.
var DialPublic = (&net.Dialer{Timeout: 5 * time.Second, Control: func(_, address string, _ syscall.RawConn) error {
	ap, err := netip.ParseAddrPort(address)
	if err != nil || !public(ap.Addr()) {
		return errPrivate
	}
	return nil
}}).DialContext

var reader = &http.Client{
	Timeout: 10 * time.Second,
	Transport: &http.Transport{
		Proxy:             nil,
		DialContext:       DialPublic,
		DisableKeepAlives: true,
	},
	CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if len(via) > 4 {
			return errors.New("çok fazla yönlendirme")
		}
		return nil
	},
}

func (x *Searcher) read(ctx context.Context, address string) (Page, error) {
	r, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return Page{}, err
	}
	if r.URL.Scheme != "http" && r.URL.Scheme != "https" {
		return Page{}, errPrivate
	}
	r.Header.Set("User-Agent", "Mozilla/5.0 (compatible)")
	r.Header.Set("Accept", "text/html,application/pdf,text/plain")
	r.Header.Set("Accept-Language", "tr,en;q=0.7")
	resp, err := reader.Do(r)
	if err != nil {
		return Page{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Page{}, fmt.Errorf("sayfa %d döndü", resp.StatusCode)
	}
	body := io.LimitReader(resp.Body, maxPageBytes)
	page := Page{URL: resp.Request.URL.String()}
	switch kind, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type")); kind {
	case "text/html", "application/xhtml+xml":
		decoded, err := charset.NewReader(body, resp.Header.Get("Content-Type"))
		if err != nil {
			return Page{}, err
		}
		page.Title, page.Text = htmlText(decoded)
	case "application/pdf", "text/plain":
		data, err := io.ReadAll(body)
		if err != nil {
			return Page{}, err
		}
		name := "sayfa.txt"
		if kind == "application/pdf" {
			name = "sayfa.pdf"
		}
		parts, err := documents.Extract(ctx, name, data)
		if err != nil {
			return Page{}, err
		}
		for _, p := range parts {
			page.Text += p.Text + "\n"
		}
	default:
		return Page{}, fmt.Errorf("okunamayan tür: %s", kind)
	}
	if r := []rune(page.Text); len(r) > maxPageText {
		page.Text = string(r[:maxPageText])
	}
	return page, nil
}

var ignored = map[atom.Atom]bool{atom.Script: true, atom.Style: true, atom.Noscript: true, atom.Nav: true, atom.Footer: true, atom.Header: true,
	atom.Aside: true, atom.Form: true, atom.Svg: true, atom.Iframe: true, atom.Template: true, atom.Button: true}

var blocks = map[atom.Atom]bool{atom.P: true, atom.Div: true, atom.Br: true, atom.Li: true, atom.Tr: true, atom.H1: true, atom.H2: true, atom.H3: true, atom.H4: true,
	atom.Section: true, atom.Article: true, atom.Pre: true, atom.Blockquote: true, atom.Table: true, atom.Ul: true, atom.Ol: true, atom.Dt: true, atom.Dd: true}

// htmlText sayfanın başlığını ve okunan metnini, her blok ayrı satırda olacak biçimde verir.
func htmlText(r io.Reader) (title, text string) {
	doc, err := html.Parse(r)
	if err != nil {
		return "", ""
	}
	var b strings.Builder
	var walk func(n *html.Node, depth int)
	walk = func(n *html.Node, depth int) {
		if depth > 500 { // bilerek derinleştirilmiş sayfa yığını taşırmasın
			return
		}
		if n.Type == html.TextNode {
			b.WriteString(strings.NewReplacer("\n", " ", "\r", " ").Replace(n.Data)) // fazla boşluk en sonda atılır
			return
		}
		if n.Type == html.ElementNode {
			if n.DataAtom == atom.Title && title == "" && n.FirstChild != nil {
				title = strings.Join(strings.Fields(n.FirstChild.Data), " ")
			}
			if ignored[n.DataAtom] || n.DataAtom == atom.Head && title != "" {
				return
			}
		}
		if n.DataAtom == atom.Title {
			return
		}
		if blocks[n.DataAtom] {
			b.WriteByte('\n')
		}
		if n.DataAtom == atom.Td || n.DataAtom == atom.Th {
			b.WriteString(" | ")
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c, depth+1)
		}
		if blocks[n.DataAtom] {
			b.WriteByte('\n')
		}
	}
	walk(doc, 0)
	var lines []string
	for line := range strings.SplitSeq(b.String(), "\n") {
		if line = strings.Join(strings.Fields(line), " "); line != "" {
			lines = append(lines, line)
		}
	}
	return title, strings.Join(lines, "\n")
}

package runs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/store"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/tools"
)

const readRunes = 6000 // read_file'ın bir seferde verdiği metin

var weekdays = [...]string{"pazar", "pazartesi", "salı", "çarşamba", "perşembe", "cuma", "cumartesi"}

func schema(properties string, required ...string) json.RawMessage {
	need, _ := json.Marshal(append([]string{}, required...))
	return json.RawMessage(fmt.Sprintf(`{"type":"object","properties":{%s},"required":%s}`, properties, need))
}

// Builtins servisin kendi araçlarıdır. Dosya araçları yalnızca sohbetin havuzunu ve projesini görür.
func Builtins(s *store.Store, search Searcher, web Web) []tools.Tool {
	pools := func(ctx context.Context, c tools.Call) []string {
		p, err := s.ChatPools(ctx, c.UserID, c.ChatID)
		if err != nil {
			return nil
		}
		return p.All()
	}
	hasPool := func(ctx context.Context, c tools.Call) bool { return len(pools(ctx, c)) > 0 }
	files := func(ctx context.Context, c tools.Call) (out []store.Item, err error) {
		for _, id := range pools(ctx, c) {
			items, err := s.ListItems(ctx, c.UserID, id)
			if err != nil {
				return nil, err
			}
			for _, i := range items {
				if i.FileID != "" {
					out = append(out, i)
				}
			}
		}
		return out, nil
	}
	return []tools.Tool{
		skillTool(s),
		{Name: "current_time", Level: tools.Read, Parameters: schema(""),
			Description: "Bugünün tarihini, haftanın gününü ve saati verir.",
			Run: func(context.Context, tools.Call) (tools.Result, error) {
				t := time.Now()
				return tools.Result{Text: fmt.Sprintf("%s, %s (UTC%s)", t.Format("2006-01-02"), weekdays[t.Weekday()]+" "+t.Format("15:04"), t.Format("-07:00"))}, nil
			}},
		{Name: "calculate", Level: tools.Read, Parameters: schema(`"expression":{"type":"string","description":"Örneğin (1250 - 199.90) * 3 ya da 240 * 15%"}`, "expression"),
			Description: "Matematik ifadesini kesin hesaplar. Ondalık ayracı noktadır. + - * / % ^ ayraç ve sqrt kullanılabilir.",
			Run: func(_ context.Context, c tools.Call) (tools.Result, error) {
				var in struct{ Expression string }
				if err := tools.Decode(c.Args, &in); err != nil {
					return tools.Result{}, err
				}
				out, err := tools.Calculate(in.Expression)
				return tools.Result{Text: out}, err
			}},
		{Name: "list_files", Level: tools.Read, Private: true, Ready: hasPool, Parameters: schema(""),
			Description: "Bu sohbete bağlı dosyaların adlarını listeler.",
			Run: func(ctx context.Context, c tools.Call) (tools.Result, error) {
				list, err := files(ctx, c)
				var b strings.Builder
				for i, f := range list {
					if i == 100 {
						fmt.Fprintf(&b, "ve %d dosya daha\n", len(list)-i)
						break
					}
					b.WriteString(fileName(f) + "\n")
				}
				return tools.Result{Text: b.String()}, err
			}},
		{Name: "read_file", Level: tools.Read, Private: true, Ready: hasPool,
			Parameters:  schema(`"name":{"type":"string","description":"list_files'ın verdiği ad"},"start":{"type":"integer","description":"Kaçıncı bölümden başlanacağı; ilk okumada verme"}`, "name"),
			Description: "Bu sohbete bağlı bir dosyanın metnini okur. Uzun dosya bölüm bölüm okunur.",
			Run: func(ctx context.Context, c tools.Call) (tools.Result, error) {
				var in struct {
					Name  string
					Start int
				}
				if err := tools.Decode(c.Args, &in); err != nil {
					return tools.Result{}, err
				}
				list, err := files(ctx, c)
				if err != nil {
					return tools.Result{}, err
				}
				return readPart(ctx, s, c.UserID, list, in.Name, in.Start)
			}},
		{Name: "search_knowledge", Level: tools.Read, Private: true, Ready: func(ctx context.Context, c tools.Call) bool { return search != nil && hasPool(ctx, c) },
			Parameters:  schema(`"query":{"type":"string"}`, "query"),
			Description: "Bu sohbete bağlı dosyalarda konuyla ilgili bölümleri arar.",
			Run: func(ctx context.Context, c tools.Call) (tools.Result, error) {
				var in struct{ Query string }
				if err := tools.Decode(c.Args, &in); err != nil {
					return tools.Result{}, err
				}
				hits, err := search.Search(ctx, c.UserID, pools(ctx, c), in.Query)
				var out tools.Result
				for _, h := range hits[:min(len(hits), 5)] {
					out.Sources = append(out.Sources, store.Source{FileID: h.FileID, Name: h.Name, Label: h.Label, Text: h.Text})
				}
				if len(hits) > 0 { // en uygun dosya tabloysa hesabı da gider
					if src, err := figureSource(ctx, s, hits[0].FileID, hits[0].Name, in.Query); err != nil {
						return out, err
					} else if src.Text != "" {
						out.Sources = append(out.Sources, src)
					}
				}
				if len(hits) == 0 {
					out.Text = nothingFound
				}
				return out, err
			}},
		{Name: "web_search", Level: tools.Network, Ready: func(ctx context.Context, _ tools.Call) bool { return web != nil && web.Ready(ctx) },
			Parameters:  schema(`"query":{"type":"string","description":"Kısa arama sorgusu; kişisel bilgi yazma"}`, "query"),
			Description: "İnternette arar ve bulduğu sayfaların ilgili yerlerini verir. Güncel bilgi gerektiğinde kullan.",
			Run: func(ctx context.Context, c tools.Call) (tools.Result, error) {
				var in struct{ Query string }
				if err := tools.Decode(c.Args, &in); err != nil {
					return tools.Result{}, err
				}
				query := oneLine(in.Query)
				if query == "" {
					return tools.Result{}, errors.New("sorgu boş")
				}
				found, err := web.Lookup(ctx, query)
				if err != nil {
					return tools.Result{}, err
				}
				return webResult(pageSources(found, query, 700)), nil
			}},
		{Name: "open_page", Level: tools.Network, Ready: func(context.Context, tools.Call) bool { return web != nil },
			Parameters:  schema(`"url":{"type":"string"},"topic":{"type":"string","description":"Sayfada aranan konu"}`, "url"),
			Description: "Verilen adresteki web sayfasını açıp metnini okur.",
			Run: func(ctx context.Context, c tools.Call) (tools.Result, error) {
				var in struct{ URL, Topic string }
				if err := tools.Decode(c.Args, &in); err != nil {
					return tools.Result{}, err
				}
				if len(links(in.URL)) != 1 {
					return tools.Result{}, errors.New("adres http:// ya da https:// ile başlamalı")
				}
				return webResult(pageSources(web.Open(ctx, []string{strings.TrimSpace(in.URL)}), in.Topic, 2000)), nil
			}},
	}
}

func webResult(sources []store.Source) (out tools.Result) {
	if out.Sources = sources; len(sources) == 0 {
		out.Text = noPages
	}
	return out
}

func fileName(f store.Item) string {
	if f.Path != "" {
		return f.Path
	}
	return f.Name
}

func readPart(ctx context.Context, s *store.Store, userID string, list []store.Item, name string, start int) (out tools.Result, err error) {
	wanted, id, full := store.Fold(strings.TrimSpace(name)), "", ""
	for _, f := range list {
		if n := store.Fold(fileName(f)); wanted != "" && (n == wanted || id == "" && strings.Contains(n, wanted)) {
			id, full = f.FileID, fileName(f)
		}
	}
	if id == "" {
		return out, errors.New("bu adda bir dosya yok; list_files ile adlara bak")
	}
	_, parts, err := s.ReadFile(ctx, userID, id)
	if err != nil {
		return out, err
	}
	start = max(1, start)
	if start > len(parts) {
		return out, fmt.Errorf("dosya %d bölüm", len(parts))
	}
	var b strings.Builder
	end := start - 1
	for size := 0; end < len(parts); end++ {
		if size += len([]rune(parts[end].Text)); size > readRunes && b.Len() > 0 {
			break
		}
		b.WriteString(parts[end].Text + "\n")
	}
	label := parts[start-1].Label
	if last := parts[end-1].Label; last != label {
		label += " ile " + last + " arası"
	}
	out.Sources = []store.Source{{FileID: id, Name: full, Label: label, Text: strings.TrimSpace(b.String())}}
	if start == 1 {
		src, err := figureSource(ctx, s, id, full, "")
		if err != nil {
			return out, err
		}
		if src.Text != "" {
			out.Sources = append([]store.Source{src}, out.Sources...)
		}
	}
	if end < len(parts) {
		out.Text = fmt.Sprintf("Dosya %d bölüm; devamı için start=%d ver.", len(parts), end+1)
	}
	return out, nil
}

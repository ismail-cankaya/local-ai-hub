package apps

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/engine"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/store"
)

const (
	maxHits = 8
	maxRead = 20_000 // bir okumada en çok karakter
)

type pool struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Files int    `json:"files"`
}

type poolList struct {
	Pools []pool `json:"pools"`
}

type searchInput struct {
	Query string `json:"query" jsonschema:"Aranacak soru ya da anahtar kelimeler"`
	Pool  string `json:"pool,omitempty" jsonschema:"Yalnızca bu havuzda ara (list_pools ile gelen id); boşsa hepsinde"`
}

type hitList struct {
	Hits []store.PartHit `json:"hits"`
}

type readInput struct {
	FileID string `json:"fileId" jsonschema:"search_knowledge sonucundaki fileId"`
	Start  int    `json:"start,omitempty" jsonschema:"Kaçıncı karakterden başlanacağı; uzun belgede önceki cevaptaki next"`
}

type document struct {
	Name string `json:"name"`
	Text string `json:"text"`
	Next int    `json:"next,omitempty"` // 0: belge bitti
}

// mcp anahtara açılan havuzları salt okunur sunar. Durumsuzdur: her istek kendi anahtarıyla gelir.
func (s *Service) mcp() http.Handler {
	server := func(r *http.Request) *mcp.Server {
		a := appOf(r.Context())
		m := mcp.NewServer(&mcp.Implementation{Name: "local-ai-hub", Title: "Yerel bilgi havuzu", Version: "1"}, nil)
		reads := &mcp.ToolAnnotations{ReadOnlyHint: true}
		mcp.AddTool(m, &mcp.Tool{Name: "list_pools", Description: "Bu anahtara açık bilgi havuzlarını listeler.", Annotations: reads}, counted(s, func(ctx context.Context, _ struct{}) (poolList, error) {
			out := poolList{[]pool{}}
			for _, id := range a.Pools {
				c, err := s.store.GetCollection(ctx, a.UserID, id)
				if errors.Is(err, store.ErrNotFound) {
					continue // havuz silinmiş
				}
				if err != nil {
					return out, err
				}
				out.Pools = append(out.Pools, pool{c.ID, c.Name, c.Files})
			}
			return out, nil
		}))
		mcp.AddTool(m, &mcp.Tool{Name: "search_knowledge", Description: "Bilgi havuzlarında arar; ilgili belge parçalarını kaynağıyla verir.", Annotations: reads}, counted(s, func(ctx context.Context, in searchInput) (hitList, error) {
			pools := a.Pools
			if in.Pool != "" {
				if !slices.Contains(pools, in.Pool) {
					return hitList{}, bad("Bu anahtara açık böyle bir havuz yok.")
				}
				pools = []string{in.Pool}
			}
			if strings.TrimSpace(in.Query) == "" {
				return hitList{}, bad("query boş.")
			}
			if len(pools) == 0 {
				return hitList{}, bad("Bu anahtara hiçbir havuz açılmamış.")
			}
			hits, err := s.search.Search(ctx, a.UserID, pools, in.Query)
			if hits == nil {
				hits = []store.PartHit{}
			}
			return hitList{hits[:min(len(hits), maxHits)]}, err
		}))
		mcp.AddTool(m, &mcp.Tool{Name: "read_document", Description: "Aramada bulunan belgenin metnini okur.", Annotations: reads}, counted(s, func(ctx context.Context, in readInput) (document, error) {
			ok, err := s.store.InPools(ctx, a.UserID, in.FileID, a.Pools)
			if err != nil {
				return document{}, err
			}
			if !ok {
				return document{}, bad("Bu anahtara açık böyle bir belge yok.")
			}
			f, parts, err := s.store.ReadFile(ctx, a.UserID, in.FileID)
			if err != nil {
				return document{}, err
			}
			var b strings.Builder
			for _, p := range parts {
				fmt.Fprintf(&b, "[%s]\n%s\n\n", p.Label, p.Text)
			}
			text := []rune(b.String())
			from := min(max(in.Start, 0), len(text))
			to := min(from+maxRead, len(text))
			out := document{Name: f.Name, Text: string(text[from:to])}
			if to < len(text) {
				out.Next = to
			}
			return out, nil
		}))
		return m
	}
	// Host denetimi SDK'da kapalı: kimlik anahtardır ve Docker kapsayıcısı başka adla gelir.
	return mcp.NewStreamableHTTPHandler(server, &mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true, DisableLocalhostProtection: true, MaxRequestBodyBytes: 1 << 20})
}

// counted aracı sınıra ve kullanım kaydına bağlar.
func counted[In, Out any](s *Service, run func(context.Context, In) (Out, error)) mcp.ToolHandlerFor[In, Out] {
	return func(ctx context.Context, req *mcp.CallToolRequest, in In) (*mcp.CallToolResult, Out, error) {
		var out Out
		end, err := s.begin(ctx, "mcp", req.Params.Name)
		if err != nil {
			return nil, out, err
		}
		out, err = run(ctx, in)
		end(engine.Result{}, err)
		if err != nil {
			return nil, out, asFailure(err) // iç hatanın ayrıntısı dışarı gitmez
		}
		return nil, out, nil
	}
}

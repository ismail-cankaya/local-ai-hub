package browser

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/store"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/tools"
)

const rules = "browse_ araçları gerçek bir tarayıcı penceresini kullanır. Öğeler [e5 bağlantı: Ad] biçiminde yazılır; tıklarken ve yazarken e5 numarasını ve adını ver. " +
	"Numaralar her adımda değişir. Giriş, ödeme ve gönderme adımlarını yapamazsın: araç bunu söylediğinde dur, kullanıcıya pencerede ne yapması gerektiğini anlat ve bitince \"devam\" yazmasını iste."

// Tools bilgisayarın sahibine, kendisi açınca verilen araçlardır.
func (b *Browser) Tools() []tools.Tool {
	ready := func(_ context.Context, c tools.Call) bool { return b.path != "" && c.UserID == store.LocalUserID }
	tool := func(name string, level tools.Level, about, parameters string, run func(ctx context.Context, c tools.Call) (Page, int, error)) tools.Tool {
		return tools.Tool{Name: name, Level: level, Group: "browser", OptIn: true, Ready: ready, Repeat: true, Steps: 20, Timeout: 90 * time.Second, Description: about, Parameters: json.RawMessage(parameters),
			Run: func(ctx context.Context, c tools.Call) (tools.Result, error) {
				page, part, err := run(ctx, c)
				if err != nil {
					return tools.Result{}, err
				}
				out := tools.Result{Text: describe(page, part)}
				if len(page.Shot) > 0 {
					out.Files = []store.CallFile{{Name: "ekran.jpg", Mime: "image/jpeg", Size: int64(len(page.Shot)), Data: page.Shot}}
				}
				return out, nil
			}}
	}
	act := func(method string) func(ctx context.Context, c tools.Call) (Page, int, error) {
		return func(ctx context.Context, c tools.Call) (Page, int, error) {
			var in struct{ Ref, Name, Text string }
			if err := tools.Decode(c.Args, &in); err != nil {
				return Page{}, 1, err
			}
			ref, _ := json.Marshal(strings.Trim(in.Ref, "[] "))
			name, _ := json.Marshal(in.Name)
			text, _ := json.Marshal(in.Text)
			call := fmt.Sprintf("hub.%s(%s, %s, %s)", method, ref, name, text)
			page, err := b.with(ctx, c.ChatID, false, func(w *window) (Page, error) { return w.act(ctx, call) })
			return page, 1, err
		}
	}
	const refOnly = `{"type":"object","properties":{"ref":{"type":"string","description":"Öğenin numarası, örneğin e5"},"name":{"type":"string","description":"Öğenin sayfadaki adı"}},"required":["ref","name"]}`
	list := []tools.Tool{
		tool("browse_open", tools.Network, "Adresi tarayıcı penceresinde açar; sayfanın yazısını ve tıklanabilir öğelerini verir.",
			`{"type":"object","properties":{"url":{"type":"string"}},"required":["url"]}`,
			func(ctx context.Context, c tools.Call) (Page, int, error) {
				var in struct{ URL string }
				if err := tools.Decode(c.Args, &in); err != nil {
					return Page{}, 1, err
				}
				page, err := b.with(ctx, c.ChatID, true, func(w *window) (Page, error) { return w.visit(ctx, in.URL) })
				return page, 1, err
			}),
		tool("browse_read", tools.Read, "Penceredeki sayfayı yeniden okur. Uzun sayfanın devamı için part ver.",
			`{"type":"object","properties":{"part":{"type":"integer","minimum":1}}}`,
			func(ctx context.Context, c tools.Call) (Page, int, error) {
				in := struct{ Part int }{1}
				if err := tools.Decode(c.Args, &in); err != nil {
					return Page{}, 1, err
				}
				page, err := b.with(ctx, c.ChatID, false, func(w *window) (Page, error) { return w.look(ctx, "") })
				return page, in.Part, err
			}),
		tool("browse_click", tools.Network, "Sayfadaki bir bağlantıya ya da düğmeye tıklar.", refOnly, act("click")),
		tool("browse_type", tools.Network, "Sayfadaki bir alana yazar ya da listeden seçer.",
			`{"type":"object","properties":{"ref":{"type":"string"},"name":{"type":"string","description":"Alanın sayfadaki adı"},"text":{"type":"string"}},"required":["ref","name","text"]}`, act("type")),
	}
	list[0].Rules = rules
	return list
}

func describe(p Page, part int) string {
	var b strings.Builder
	if p.Stop != "" {
		fmt.Fprintf(&b, "DURDU: bu adım (%s) kullanıcıya bırakıldı ve yapılmadı. Başka araç çağırma; kullanıcıya tarayıcı penceresinde ne yapacağını söyle ve bitince \"devam\" yazmasını iste.\n\n", p.Stop)
	} else if len(p.Blocked) > 0 {
		fmt.Fprintf(&b, "Sayfa şuraya veri göndermek istedi, engellendi: %s.\n\n", strings.Join(slices.Compact(slices.Sorted(slices.Values(p.Blocked))), ", "))
	}
	text := []rune(p.Text)
	parts := max(1, (len(text)+partSize-1)/partSize)
	part = min(max(part, 1), parts)
	fmt.Fprintf(&b, "Sayfa: %s\nAdres: %s\n", p.Title, p.URL)
	if parts > 1 {
		fmt.Fprintf(&b, "Bölüm %d / %d\n", part, parts)
	}
	b.WriteString("\n" + string(text[(part-1)*partSize:min(len(text), part*partSize)]))
	return b.String()
}

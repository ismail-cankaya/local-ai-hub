package runs

import (
	"context"
	"strings"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/store"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/tools"
)

// skillText seçilen becerinin talimata eklenen halidir.
func skillText(name, steps string) string {
	if steps == "" {
		return ""
	}
	return "Kullanıcı bu istek için \"" + name + "\" becerisini seçti. Şu adımları uygula:\n" + steps
}

// skillTool modelin, kullanıcının izin verdiği becerileri kendisi açmasını sağlar (ADR-0037).
func skillTool(s *store.Store) tools.Tool {
	usable := func(ctx context.Context, c tools.Call) (out []store.Skill) {
		list, err := s.Skills(ctx, c.UserID)
		if err != nil {
			return nil
		}
		for _, k := range list {
			if k.Auto {
				out = append(out, k)
			}
		}
		return out
	}
	return tools.Tool{Name: "use_skill", Level: tools.Read, Parameters: schema(`"name":{"type":"string","description":"Becerinin listedeki adı"}`, "name"),
		Rules: "İstek use_skill listesindeki bir beceriye uyuyorsa önce onu aç. Becerinin adımlarını kullanıcı yazdı; onları uygula.",
		Ready: func(ctx context.Context, c tools.Call) bool { return len(usable(ctx, c)) > 0 },
		Describe: func(ctx context.Context, c tools.Call) string {
			var b strings.Builder
			b.WriteString("Kullanıcının hazırladığı bir iş tarifini açar. Beceriler:")
			for _, k := range usable(ctx, c) {
				b.WriteString("\n- " + k.Name + ": " + k.Description)
			}
			return b.String()
		},
		Run: func(ctx context.Context, c tools.Call) (tools.Result, error) {
			var in struct{ Name string }
			if err := tools.Decode(c.Args, &in); err != nil {
				return tools.Result{}, err
			}
			for _, k := range usable(ctx, c) {
				if strings.EqualFold(strings.TrimSpace(in.Name), k.Name) {
					return tools.Result{Text: k.Steps}, nil
				}
			}
			return tools.Result{Text: "Bu adda bir beceri yok; adı listedeki gibi yaz."}, nil
		}}
}

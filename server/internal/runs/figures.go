package runs

import (
	"context"
	"fmt"
	"strings"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/documents"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/store"
)

const figureLabel = "program hesabı"

// figureSource tablo dosyasının kodla yapılmış hesabıdır; dosya tablo değilse Text boştur (ADR-0045).
func figureSource(ctx context.Context, s *store.Store, fileID, name, question string) (store.Source, error) {
	if !documents.Tabular(name) {
		return store.Source{}, nil
	}
	data, err := s.FileData(ctx, fileID)
	if err != nil || data == nil {
		return store.Source{}, err
	}
	return store.Source{FileID: fileID, Name: name, Label: figureLabel, Text: documents.Figures(name, data, question, store.Fold)}, nil
}

// withFigures sohbetteki ve bulunan bölümlerdeki tablo dosyalarının hesabını first'ten başlayan numaralarla verir.
func (m *Manager) withFigures(ctx context.Context, files []store.Source, question string, first, budget int, guard *screen) (block string, sources []store.Source, err error) {
	var b strings.Builder
	seen := map[string]bool{}
	budget -= EstimateTokens(documents.FigureRules)
	for _, f := range files {
		if f.FileID == "" || seen[f.FileID] {
			continue
		}
		seen[f.FileID] = true
		src, err := figureSource(ctx, m.store, f.FileID, f.Name, question)
		if err != nil {
			return "", nil, err
		}
		if src.Text == "" {
			continue
		}
		src.N = first + len(sources)
		head := fmt.Sprintf("[%d] %s, %s\n", src.N, src.Name, src.Label)
		if src.Text = wholeLines(src.Text, budget-EstimateTokens(head)); src.Text == "" {
			break
		}
		text := head + guard.clean(src.Name, src.Label, src.Text) + "\n\n" // hücrede de gizli istek olabilir
		budget -= EstimateTokens(text)
		b.WriteString(text)
		sources = append(sources, src)
	}
	if len(sources) == 0 {
		return "", nil, nil
	}
	return documents.FigureRules + "\n\n" + b.String(), sources, nil
}

// wholeLines metni sığan son satırda keser; yarım kalan sayı yanlış sayıdır.
func wholeLines(text string, tokens int) string {
	cut := clip(text, tokens)
	if cut == text {
		return text
	}
	return cut[:max(0, strings.LastIndexByte(cut, '\n'))]
}

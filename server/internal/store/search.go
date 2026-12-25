package store

import (
	"context"
	"strings"
	"unicode"
)

type Hit struct {
	Chat    Chat   `json:"chat"`
	Excerpt string `json:"excerpt"`
}

const maxHits = 50

// Search bütün kelimeleri aynı mesajda ya da başlıkta geçen sohbetleri, en uygunu başta döner.
func (s *Store) Search(ctx context.Context, userID, query string) ([]Hit, error) {
	words := strings.FieldsFunc(fold(query), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) })
	if len(words) == 0 {
		return []Hit{}, nil
	}
	// Kelimeler yalnızca harf ve rakamdır, tırnak içinde FTS işleci sayılmaz.
	match := `"` + strings.Join(words, `"* "`) + `"*`
	rows, err := s.db.QueryContext(ctx, `
		WITH hits AS (
			SELECT chat_id, message_id, rank, row_number() OVER (PARTITION BY chat_id ORDER BY rank) AS n
			FROM (SELECT chat_id, message_id, rank FROM search WHERE search MATCH ? ORDER BY rank)
		)
		SELECT `+chatColumns+`, coalesce(m.content, '')
		FROM hits JOIN chats c ON c.id = hits.chat_id LEFT JOIN messages m ON m.id = hits.message_id
		WHERE hits.n = 1 AND c.user_id = ? AND c.deleted_at IS NULL ORDER BY hits.rank LIMIT ?`, match, userID, maxHits)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Hit{}
	for rows.Next() {
		var content string
		c, err := scanChat(rows, &content)
		if err != nil {
			return nil, err
		}
		out = append(out, Hit{Chat: c, Excerpt: excerpt(content, words)})
	}
	return out, rows.Err()
}

// foldRune harfleri birebir çevirir; böylece çevrilmiş metindeki yer özgün metinde de aynıdır.
func foldRune(r rune) rune {
	switch r = unicode.ToLower(r); r {
	case 'ı', 'î', 'İ':
		return 'i'
	case 'ş':
		return 's'
	case 'ğ':
		return 'g'
	case 'ç':
		return 'c'
	case 'ö':
		return 'o'
	case 'ü', 'û':
		return 'u'
	case 'â':
		return 'a'
	}
	return r
}

// Fold metni aramaya hazırlar: küçük harf, Türkçe harfler sade.
func Fold(s string) string { return fold(s) }

func fold(s string) string { return strings.Map(foldRune, s) }

// excerpt aranan ilk kelimenin çevresini özgün yazımıyla verir.
func excerpt(content string, words []string) string {
	text := []rune(strings.Join(strings.Fields(content), " "))
	folded := fold(string(text))
	at := 0
	for _, w := range words {
		if i := strings.Index(folded, w); i >= 0 {
			at = len([]rune(folded[:i]))
			break
		}
	}
	from, to := max(0, at-40), min(len(text), at+100)
	out := string(text[from:to])
	if from > 0 {
		out = "…" + out
	}
	if to < len(text) {
		out += "…"
	}
	return out
}

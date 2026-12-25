package store

import (
	"context"
	"slices"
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

// Words metnin aramaya hazır kelimeleridir.
func Words(text string) []string {
	return strings.FieldsFunc(fold(text), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) })
}

// common soruda sık geçen, aramaya yaramayan kelimelerdir. "şu" yoktur: sadeleşince "su" ile karışır.
var common = func() map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(fold(`ve veya ya ile ama fakat için gibi kadar daha çok az en bir bu o ne nedir neler neden niye niçin nasıl
		hangi hangisi hangileri hangisidir kim kimin kime nerede nereye nereden neresi kaç kaçta kaçında kaçıncı zaman mi mı mu mü midir mıdır de da ki
		ise olan oldu olur olarak olup var yok mı bana bize sen ben biz söyle söyler anlat açıkla göre sonra önce her şey peki ya hakkında ilgili
		the of and is are what which how when where who why to in on for`)) {
		m[w] = true
	}
	return m
}()

// Keywords sorunun aranacak kelimelerini verir. Türkçede ek sonda olduğundan uzun kelimenin yalnızca başı alınır.
func Keywords(question string) (out []string) {
	for _, w := range Words(question) {
		r := []rune(w)
		if len(r) < 2 || common[w] {
			continue
		}
		switch n := len(r); {
		case n >= 8:
			r = r[:5]
		case n >= 5:
			r = r[:4]
		case n == 4 && !unicode.IsNumber(r[0]):
			r = r[:3]
		}
		if !slices.Contains(out, string(r)) {
			out = append(out, string(r))
		}
	}
	return out
}

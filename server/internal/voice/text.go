package voice

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

const maxSentence = 300 // daha uzunu virgülden bölünür; ilk ses gecikmesin

type rule struct {
	find *regexp.Regexp
	with string
}

func rules(pairs ...string) (out []rule) {
	for i := 0; i < len(pairs); i += 2 {
		out = append(out, rule{regexp.MustCompile(pairs[i]), pairs[i+1]})
	}
	return out
}

func apply(rs []rule, text string) string {
	for _, r := range rs {
		text = r.find.ReplaceAllString(text, r.with)
	}
	return text
}

var (
	// Satırın başındaki başlık, madde ve alıntı işaretleri.
	lead      = regexp.MustCompile(`^\s*(#{1,6}\s+|[-*+]\s+(\[[ xX]\]\s+)?|>\s?)+`)
	block     = regexp.MustCompile(`^\s*(#{1,6}\s|[-*+]\s|\d+[.)]\s|>|\|)`)
	rulerLine = regexp.MustCompile(`^[\s|:*_-]+$`)

	inline = rules(
		`!\[[^\]]*\]\([^)]*\)`, ``,
		`\[([^\]]+)\]\([^)]*\)`, `$1`,
		`\[\d+(,\s*\d+)*\]`, ``,
		`https?://\S+`, `bağlantı`,
		`<[^<>]{1,200}>`, ``,
		"`+", ``,
		`\*+|~~|\b__|__\b`, ``,
	)
	abbreviations = rules(
		`\bDr\.`, `Doktor`, `\bProf\.`, `Profesör`, `\bDoç\.`, `Doçent`, `\bAv\.`, `Avukat`,
		`\bvb\.`, `ve benzeri`, `\bvs\.`, `vesaire`, `\bvd\.`, `ve diğerleri`, `(^|\s)([Öö])rn\.`, `$1${2}rneğin`,
		`\bbkz\.`, `bakınız`, `\bBkz\.`, `Bakınız`, `\byy\.`, `yüzyıl`, `\bTel\.`, `Telefon`, `\bNo\.`, `Numara`,
	)
	numbers = rules(
		`\b(\d{1,2}):(\d{2})\b`, `$1 $2`,
		`%\s?(\d)`, `yüzde $1`,
		`(\d)\s?(₺|TL\b)`, `$1 lira`,
		`₺\s?([\d.,]*\d)`, `$1 lira`,
		`\$\s?([\d.,]*\d)`, `$1 dolar`,
		`€\s?([\d.,]*\d)`, `$1 avro`,
		`(\d)\s?€`, `$1 avro`,
		`(\d)\s?°C\b`, `$1 derece`,
		`\s[&]\s`, ` ve `,
	)
	date      = regexp.MustCompile(`\b(\d{1,2})[./](\d{1,2})[./](\d{4})\b`)
	thousands = regexp.MustCompile(`\b\d{1,3}(\.\d{3})+\b`)
	months    = []string{"Ocak", "Şubat", "Mart", "Nisan", "Mayıs", "Haziran", "Temmuz", "Ağustos", "Eylül", "Ekim", "Kasım", "Aralık"}
)

// Sentences cevabı okunacak cümlelere böler. Metin büyürken sondan bir önceki cümle artık değişmez;
// akan cevap bu sayede bitmeden okunur.
func Sentences(markdown string) (out []string) {
	var paragraph []string
	flush := func() {
		out = append(out, split(strings.Join(paragraph, " "))...)
		paragraph = nil
	}
	fenced := ""
	for _, line := range strings.Split(markdown, "\n") {
		trimmed := strings.TrimSpace(line)
		if fenced != "" {
			if strings.HasPrefix(trimmed, fenced) {
				fenced = ""
			}
			continue
		}
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			flush()
			fenced = trimmed[:3]
			continue
		}
		if trimmed == "" || rulerLine.MatchString(trimmed) {
			flush()
			continue
		}
		own := block.MatchString(line)
		if own {
			flush()
		}
		if strings.HasPrefix(trimmed, "|") {
			cells := strings.Split(strings.Trim(trimmed, "| "), "|")
			for i := range cells {
				cells[i] = strings.TrimSpace(cells[i])
			}
			trimmed = strings.Join(cells, ", ")
		}
		paragraph = append(paragraph, lead.ReplaceAllString(trimmed, ""))
		if own && strings.HasPrefix(strings.TrimSpace(line), "#") {
			flush()
		}
	}
	flush()
	return out
}

func split(text string) (out []string) {
	text = apply(abbreviations, apply(inline, text))
	text = date.ReplaceAllStringFunc(text, func(s string) string {
		p := date.FindStringSubmatch(s)
		m := strings.TrimLeft(p[2], "0")
		for i, name := range months {
			if m == strconv.Itoa(i+1) {
				return strings.TrimLeft(p[1], "0") + " " + name + " " + p[3]
			}
		}
		return s
	})
	text = thousands.ReplaceAllStringFunc(text, func(s string) string { return strings.ReplaceAll(s, ".", "") })
	text = strings.Map(func(r rune) rune {
		if unicode.Is(unicode.So, r) || unicode.Is(unicode.Cf, r) || r == '\ufe0f' { // emoji ve görünmeyenler
			return -1
		}
		return r
	}, apply(numbers, text))
	runes := []rune(strings.Join(strings.Fields(text), " "))
	start := 0
	add := func(end int) {
		if s := strings.TrimSpace(string(runes[start:end])); strings.IndexFunc(s, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }) >= 0 {
			out = append(out, s)
		}
		start = end
	}
	for i := 0; i < len(runes); i++ {
		switch {
		case ends(runes, i):
			add(i + 1)
		case i-start >= maxSentence-1:
			end := i
			for j := i; j > start+maxSentence/2; j-- {
				if runes[j] == ' ' {
					end = j
					if j > start && strings.ContainsRune(",;:", runes[j-1]) {
						break
					}
				}
			}
			add(end)
		}
	}
	add(len(runes))
	return out
}

// ends i'deki işaretin cümleyi bitirip bitirmediğini söyler. Sıra sayısındaki nokta ("3. kat") bitirmez.
func ends(r []rune, i int) bool {
	if !strings.ContainsRune(".!?…", r[i]) || i+2 >= len(r) || r[i+1] != ' ' {
		return false
	}
	if r[i] != '.' {
		return true
	}
	digits := 0
	for j := i - 1; j >= 0 && unicode.IsDigit(r[j]); j-- {
		digits++
	}
	if digits > 0 && digits < 4 {
		return false
	}
	return !unicode.IsLower(r[i+2])
}

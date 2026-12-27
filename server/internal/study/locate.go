package study

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

const minQuote = 12 // harf ve rakam

// squeeze yalnızca harf ve rakamları küçük harfle bırakır; at her karakterin metindeki yeridir.
func squeeze(text string) (out []rune, at []int) {
	for i, r := range text {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			continue
		}
		switch r = unicode.ToLower(r); r {
		case 'ı', 'İ':
			r = 'i'
		}
		out, at = append(out, r), append(at, i)
	}
	return out, at
}

func plain(text string) string {
	r, _ := squeeze(text)
	return string(r)
}

// locate alıntıyı metinde arar ve metnin aslını döner; boşluk, noktalama, satır sonu tiresi ve harf boyu farkı sayılmaz.
func locate(text, quote string) (string, bool) {
	want := plain(quote)
	if utf8.RuneCountInString(want) < minQuote {
		return "", false
	}
	runes, at := squeeze(text)
	have := string(runes)
	i := strings.Index(have, want)
	if i < 0 {
		return "", false
	}
	first := utf8.RuneCountInString(have[:i])
	last := first + utf8.RuneCountInString(want) - 1
	_, size := utf8.DecodeRuneInString(text[at[last]:])
	end := at[last] + size
	for end < len(text) && strings.ContainsRune(".!?)”\"", rune(text[end])) {
		end++
	}
	return text[at[first]:end], true
}

var number = regexp.MustCompile(`\d+(?:[.,]\d+)*`)

// supported cevabın sayıları ve en az bir sözcük kökü bölümde geçiyor mu bakar.
func supported(answer, text string) bool {
	numbers := map[string]bool{}
	for _, n := range number.FindAllString(text, -1) {
		numbers[n] = true
	}
	found := false
	for _, n := range number.FindAllString(answer, -1) {
		if !numbers[n] {
			return false
		}
		found = true
	}
	if found {
		return true
	}
	have := plain(text)
	long := false
	for _, word := range strings.FieldsFunc(answer, func(r rune) bool { return !unicode.IsLetter(r) }) {
		if r := []rune(plain(word)); len(r) >= 4 {
			long = true
			if strings.Contains(have, string(r[:4])) {
				return true
			}
		}
	}
	short := plain(answer)
	return !long && short != "" && strings.Contains(have, short)
}

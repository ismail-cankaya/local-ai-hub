package documents

import (
	"math/big"
	"regexp"
	"strings"
)

var (
	plainNumber = regexp.MustCompile(`^[+-]?\d+$`)
	commaGroups = regexp.MustCompile(`^[+-]?\d{1,3}(,\d{3})+$`)
	dotGroups   = regexp.MustCompile(`^[+-]?\d{1,3}(\.\d{3})+$`)
	commaNumber = regexp.MustCompile(`^[+-]?(\d+|\d{1,3}(\.\d{3})+),\d+$`) // 1.250,50
	dotNumber   = regexp.MustCompile(`^[+-]?((\d+|\d{1,3}(,\d{3})+)?\.\d+)$`)
	scientific  = regexp.MustCompile(`^[+-]?\d(\.\d+)?[eE][+-]?\d{1,3}$`)
	units       = strings.NewReplacer("₺", "", "$", "", "€", "", "£", "", "%", "", "TL", "", "TRY", "", "USD", "", "EUR", "", " ", "", "\u00a0", "", "\u202f", "", "−", "-")
)

// style bir sütunda ondalık ayracının ne olduğudur.
type style int

const (
	unknownStyle style = iota
	commaDecimal
	dotDecimal
	mixedStyle
)

func (s style) with(o style) style {
	switch {
	case s == unknownStyle:
		return o
	case o == unknownStyle || s == o:
		return s
	}
	return mixedStyle
}

func bare(cell string) string {
	s := units.Replace(strings.TrimSpace(cell))
	if inner, ok := strings.CutPrefix(s, "("); ok && strings.HasSuffix(inner, ")") { // muhasebede eksi
		s = "-" + strings.TrimSuffix(inner, ")")
	}
	return s
}

// coded başında sıfır olan kimlik, telefon gibi değerdir; toplanmaz.
func coded(s string) bool {
	s = strings.TrimLeft(s, "+-")
	return len(s) > 1 && s[0] == '0' && s[1] >= '0' && s[1] <= '9'
}

// styleOf hücrenin yazımından ayracı anlar; "1.250" gibi iki türlü okunabilen için unknownStyle döner.
func styleOf(s string) style {
	groups := dotGroups.MatchString(s) || commaGroups.MatchString(s)
	switch {
	case groups && strings.Count(s, ".") > 1:
		return commaDecimal
	case groups && strings.Count(s, ",") > 1:
		return dotDecimal
	case groups && !coded(s):
		return unknownStyle
	case commaNumber.MatchString(s):
		return commaDecimal
	case dotNumber.MatchString(s), scientific.MatchString(s):
		return dotDecimal
	}
	return unknownStyle
}

func ambiguous(s string) bool { return styleOf(s) == unknownStyle && !plainNumber.MatchString(s) }

func numeric(s string) bool {
	if coded(s) && plainNumber.MatchString(s) {
		return false
	}
	for _, p := range []*regexp.Regexp{plainNumber, commaGroups, dotGroups, commaNumber, dotNumber, scientific} {
		if p.MatchString(s) {
			return true
		}
	}
	return false
}

func parseNumber(s string, by style) (*big.Rat, bool) {
	switch {
	case !numeric(s):
		return nil, false
	case by == commaDecimal:
		s = strings.ReplaceAll(strings.ReplaceAll(s, ".", ""), ",", ".")
	default:
		s = strings.ReplaceAll(s, ",", "")
	}
	return new(big.Rat).SetString(s)
}

// decimal sayıyı Türkçe yazımla, en çok dört basamakla verir.
func decimal(v *big.Rat) string {
	if v.IsInt() {
		return v.Num().String()
	}
	text := strings.TrimRight(strings.TrimRight(v.FloatString(4), "0"), ".")
	if text == "-0" {
		text = "0"
	}
	return strings.Replace(text, ".", ",", 1)
}

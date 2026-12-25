package workspace

import "strings"

// Line farkın bir satırıdır; Op " ", "+", "-" ya da atlanan bölüm için "@"tir.
type Line struct {
	Op   string `json:"op"`
	Text string `json:"text"`
}

const (
	around   = 3       // değişikliğin çevresinde gösterilen satır
	maxTable = 4 << 20 // satır eşleştirme tablosunun en büyük boyu
)

func lines(text string) []string {
	if text == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(strings.ReplaceAll(text, "\r\n", "\n"), "\n"), "\n")
}

// diff iki metnin satır farkını, değişmeyen uzun bölümleri atlayarak verir.
func diff(before, after string) (out []Line, added, removed int) {
	a, b := lines(before), lines(after)
	start := 0
	for start < len(a) && start < len(b) && a[start] == b[start] {
		start++
	}
	end := 0
	for end < len(a)-start && end < len(b)-start && a[len(a)-1-end] == b[len(b)-1-end] {
		end++
	}
	var all []Line
	for _, l := range a[:start] {
		all = append(all, Line{" ", l})
	}
	all = append(all, middle(a[start:len(a)-end], b[start:len(b)-end])...)
	for _, l := range a[len(a)-end:] {
		all = append(all, Line{" ", l})
	}
	near := make([]bool, len(all))
	for i, l := range all {
		switch l.Op {
		case "+":
			added++
		case "-":
			removed++
		default:
			continue
		}
		for j := max(0, i-around); j < min(len(all), i+around+1); j++ {
			near[j] = true
		}
	}
	for i, l := range all {
		if near[i] {
			out = append(out, l)
		} else if i == 0 || near[i-1] {
			out = append(out, Line{Op: "@"})
		}
	}
	return out, added, removed
}

// middle ortak altdiziyi tabloyla bulur; tablo çok büyükse bölümü bütünüyle değişmiş sayar.
func middle(a, b []string) (out []Line) {
	w := len(b) + 1
	var table []int32
	if (len(a)+1)*w <= maxTable {
		table = make([]int32, (len(a)+1)*w)
		for i := len(a) - 1; i >= 0; i-- {
			for j := len(b) - 1; j >= 0; j-- {
				if a[i] == b[j] {
					table[i*w+j] = table[(i+1)*w+j+1] + 1
				} else {
					table[i*w+j] = max(table[(i+1)*w+j], table[i*w+j+1])
				}
			}
		}
	}
	i, j := 0, 0
	for i < len(a) && j < len(b) && table != nil {
		switch {
		case a[i] == b[j]:
			out = append(out, Line{" ", a[i]})
			i, j = i+1, j+1
		case table[(i+1)*w+j] >= table[i*w+j+1]:
			out = append(out, Line{"-", a[i]})
			i++
		default:
			out = append(out, Line{"+", b[j]})
			j++
		}
	}
	for ; i < len(a); i++ {
		out = append(out, Line{"-", a[i]})
	}
	for ; j < len(b); j++ {
		out = append(out, Line{"+", b[j]})
	}
	return out
}

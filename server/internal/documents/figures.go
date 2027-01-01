package documents

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"math/big"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/xuri/excelize/v2"
)

const (
	maxFigures = 3500 // hesap metninin en çok karakteri
	maxGroups  = 24   // bir sütunda ayrı ayrı toplanan en çok değer
	maxSheets  = 6
	maxLabel   = 60
)

// FigureRules hesabın modele nasıl kullanılacağını söyler.
const FigureRules = "Program hesabı, dosyanın bütün satırlarından kodla yapılmıştır ve kesindir. Toplam, ortalama, sayım, en az ya da en çok sorulursa sayıyı buradan aynen al; kendin toplama. " +
	"Sorulan hesap burada yoksa bunu söyle, tahmin etme."

type grid struct {
	name string
	rows [][]string
	hint style // ayracı belli olmayan sütunlar için
}

type column struct {
	name   string
	cells  []string
	values []*big.Rat // sayı sütununda; okunamayan hücrede nil
	months []string   // tarih sütununda "2026-03"
	note   string
}

// Figures tablo dosyasının toplam, ortalama ve sayımlarını hesaplar. Sorudaki değerlere uyan satırlar ayrıca hesaplanır.
// Hesaplanacak bir şey yoksa boştur. fold sözcükleri karşılaştırmaya hazırlar.
func Figures(name string, data []byte, question string, fold func(string) string) string {
	var b strings.Builder
	grids := grids(name, data)
	for i, g := range grids {
		if i == maxSheets {
			fmt.Fprintf(&b, "%d sayfa daha var, hesaplanmadı.\n", len(grids)-i)
			break
		}
		b.WriteString(g.figures(question, fold, maxFigures/min(len(grids), maxSheets)))
	}
	return strings.TrimSpace(b.String())
}

func grids(name string, data []byte) (out []grid) {
	switch ext := strings.ToLower(filepath.Ext(name)); {
	case isExcel(ext):
		return sheets(data)
	case ext == ".csv" || ext == ".tsv":
		text, err := decode(data)
		if err != nil {
			return nil
		}
		comma := separator(text)
		r := csv.NewReader(strings.NewReader(text))
		r.Comma, r.FieldsPerRecord, r.LazyQuotes = comma, -1, true
		rows, err := r.ReadAll()
		if err != nil {
			return nil
		}
		hint := unknownStyle
		if comma == ';' { // Türkçe Excel'in CSV'si
			hint = commaDecimal
		}
		return []grid{{rows: rows, hint: hint}}
	}
	return nil
}

func separator(text string) rune {
	first, _, _ := strings.Cut(strings.TrimLeft(text, "\r\n"), "\n")
	best, most := ',', 0
	for _, c := range ";\t,|" {
		if n := strings.Count(first, string(c)); n > most {
			best, most = c, n
		}
	}
	return best
}

func sheets(data []byte) (out []grid) {
	if _, err := openZip(data); err != nil {
		return nil
	}
	f, err := excelize.OpenReader(bytes.NewReader(data), excelize.Options{UnzipSizeLimit: maxUnzipped, UnzipXMLSizeLimit: maxUnzipped})
	if err != nil {
		return nil
	}
	defer f.Close()
	for _, sheet := range f.GetSheetList() {
		shown, err := f.GetRows(sheet)
		if err != nil {
			continue
		}
		raw, err := f.GetRows(sheet, excelize.Options{RawCellValue: true})
		if err != nil {
			continue
		}
		for i := range raw {
			for j := range raw[i] {
				if i >= len(shown) || j >= len(shown[i]) || shown[i][j] == raw[i][j] {
					continue
				}
				serial, err := strconv.ParseFloat(raw[i][j], 64)
				if err != nil {
					continue
				}
				if looksDate(shown[i][j]) { // tarih, dosyada gün sayısı olarak durur
					if t, err := excelize.ExcelDateToTime(serial, false); err == nil {
						raw[i][j] = t.Format("2006-01-02")
					}
				} else if coded(shown[i][j]) {
					raw[i][j] = shown[i][j]
				}
			}
		}
		out = append(out, grid{name: sheet, rows: raw, hint: dotDecimal})
	}
	return out
}

func looksDate(s string) bool {
	parts := strings.FieldsFunc(s, func(r rune) bool { return r == '-' || r == '/' || r == '.' || r == ' ' })
	if len(parts) < 3 {
		return false
	}
	for _, p := range parts[:3] {
		if len(p) > 4 && !unicode.IsLetter([]rune(p)[0]) || strings.Trim(p, "0123456789") == p && !unicode.IsLetter([]rune(p)[0]) {
			return false
		}
	}
	return strings.ContainsAny(s, "0123456789")
}

var dateLayouts = []string{"2006-01-02", "02.01.2006", "2.1.2006", "02/01/2006", "2006/01/02", "2006-01-02 15:04:05", "2006-01-02T15:04:05", "02.01.2006 15:04", "2006-01-02 15:04", "02.01.2006 15:04:05", "2006-01"}

func month(s string) string {
	for _, l := range dateLayouts {
		if t, err := time.Parse(l, s); err == nil {
			return t.Format("2006-01")
		}
	}
	return ""
}

// header başlık satırının yeridir: ilk satırlar içinde, tablonun enine yakın ve sayı taşımayan ilk satır.
func header(rows [][]string) int {
	width := 0
	for _, r := range rows {
		width = max(width, filled(r))
	}
	for i, r := range rows[:min(len(rows), 10)] {
		if n := filled(r); n == 0 || n*10 < width*6 {
			continue
		}
		if slices.ContainsFunc(r, func(c string) bool { return numeric(bare(c)) || month(strings.TrimSpace(c)) != "" }) {
			return -1
		}
		return i
	}
	return -1
}

func filled(row []string) (n int) {
	for _, c := range row {
		if strings.TrimSpace(c) != "" {
			n++
		}
	}
	return n
}

var totals = []string{"toplam", "genel toplam", "ara toplam", "ortalama", "total", "subtotal", "grand total", "average"}

func (g grid) figures(question string, fold func(string) string, room int) string {
	at := header(g.rows)
	var rows [][]string
	width, skipped := 0, 0
	for _, r := range g.rows[at+1:] {
		if filled(r) == 0 {
			continue
		}
		first := strings.Trim(fold(strings.TrimSpace(r[slices.IndexFunc(r, func(c string) bool { return strings.TrimSpace(c) != "" })])), " :")
		if slices.Contains(totals, first) { // dosyanın kendi toplamı iki kez sayılmasın
			skipped++
			continue
		}
		rows, width = append(rows, r), max(width, len(r))
	}
	if len(rows) == 0 {
		return ""
	}
	cols := make([]column, width)
	for j := range cols {
		c := &cols[j]
		if at >= 0 && j < len(g.rows[at]) {
			c.name = short(g.rows[at][j])
		}
		if c.name == "" {
			c.name = fmt.Sprintf("%d. sütun", j+1)
		}
		for _, r := range rows {
			cell := ""
			if j < len(r) {
				cell = strings.TrimSpace(r[j])
			}
			c.cells = append(c.cells, cell)
		}
	}
	hint := g.hint
	if hint == unknownStyle {
		for _, c := range cols {
			hint = hint.with(c.style())
		}
	}
	counted := false
	for j := range cols {
		cols[j].read(hint)
		counted = counted || cols[j].values != nil
	}
	if !counted && len(rows) < 2 {
		return ""
	}

	var b strings.Builder
	if g.name != "" {
		fmt.Fprintf(&b, "%s: ", g.name)
	}
	fmt.Fprintf(&b, "%d veri satırı", len(rows))
	if at >= 0 {
		b.WriteString(" (başlık sayılmadı)")
	}
	if skipped > 0 {
		fmt.Fprintf(&b, "; dosyadaki %d toplam satırı hesaba katılmadı", skipped)
	}
	b.WriteString(".\n")
	everything := make([]int, len(rows))
	for i := range everything {
		everything[i] = i
	}
	b.WriteString(describe(cols, everything, true))
	if what, chosen := match(cols, len(rows), question, fold); what != "" {
		fmt.Fprintf(&b, "Yalnızca %s olan %d satır:\n%s", what, len(chosen), describe(cols, chosen, true))
	}
	for _, c := range cols {
		text := c.groups(cols, len(rows))
		if len([]rune(b.String()+text)) > room {
			b.WriteString("Kalan sütunların dökümü yer olmadığı için yazılmadı.\n")
			break
		}
		b.WriteString(text)
	}
	return b.String()
}

func short(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > maxLabel {
		return string(r[:maxLabel]) + "…"
	}
	return s
}

func (c *column) style() (s style) {
	for _, cell := range c.cells {
		if x := bare(cell); numeric(x) {
			s = s.with(styleOf(x))
		}
	}
	return s
}

// read sütunun sayı mı tarih mi olduğuna karar verir. Hücrelerin beşte dördü sayı değilse sütun metindir.
func (c *column) read(hint style) {
	full, numbers, dates, unsure := 0, 0, 0, false
	for _, cell := range c.cells {
		if cell == "" {
			continue
		}
		full++
		if x := bare(cell); numeric(x) {
			numbers++
			unsure = unsure || ambiguous(x)
		}
		if month(cell) != "" {
			dates++
		}
	}
	if full == 0 {
		return
	}
	if dates*5 >= full*4 {
		c.months = make([]string, len(c.cells))
		for i, cell := range c.cells {
			c.months[i] = month(cell)
		}
		return
	}
	if numbers*5 < full*4 {
		return
	}
	by := c.style()
	if by == unknownStyle {
		by = hint
	}
	if by == mixedStyle || by == unknownStyle && unsure {
		c.note = "sayıların yazımı belirsiz (1.250 bin mi, bir mi?), hesaplanmadı"
		return
	}
	c.values = make([]*big.Rat, len(c.cells))
	bad := 0
	for i, cell := range c.cells {
		if cell == "" {
			continue
		}
		v, ok := parseNumber(bare(cell), by)
		if !ok {
			bad++
			continue
		}
		c.values[i] = v
	}
	if bad > 0 {
		c.note = fmt.Sprintf("sayı olmayan %d hücre atlandı", bad)
	}
}

type tally struct {
	n         int
	sum       *big.Rat
	low, high int // satır
}

func (c *column) tally(rows []int) (t tally) {
	t.sum = new(big.Rat)
	for _, i := range rows {
		v := c.values[i]
		if v == nil {
			continue
		}
		if t.n == 0 || v.Cmp(c.values[t.low]) < 0 {
			t.low = i
		}
		if t.n == 0 || v.Cmp(c.values[t.high]) > 0 {
			t.high = i
		}
		t.n++
		t.sum.Add(t.sum, v)
	}
	return t
}

func describe(cols []column, rows []int, extremes bool) string {
	var b strings.Builder
	for _, c := range cols {
		if c.values == nil {
			if c.note != "" {
				fmt.Fprintf(&b, "- %s: %s.\n", c.name, c.note)
			}
			continue
		}
		t := c.tally(rows)
		if t.n == 0 {
			continue
		}
		fmt.Fprintf(&b, "- %s: %d sayı, toplam %s, ortalama %s", c.name, t.n, decimal(t.sum), decimal(new(big.Rat).Quo(t.sum, big.NewRat(int64(t.n), 1))))
		if extremes {
			fmt.Fprintf(&b, ", en az %s%s, en çok %s%s", decimal(c.values[t.low]), rowName(cols, t.low), decimal(c.values[t.high]), rowName(cols, t.high))
		}
		if c.note != "" {
			b.WriteString("; " + c.note)
		}
		b.WriteString(".\n")
	}
	return b.String()
}

// rowName satırı ilk metin sütunuyla tanıtır.
func rowName(cols []column, row int) string {
	for _, c := range cols {
		if c.values == nil && c.months == nil && c.note == "" && c.cells[row] != "" {
			return " (" + short(c.cells[row]) + ")"
		}
	}
	return ""
}

// keys satırların bu sütundaki grubudur; tarihte ay.
func (c *column) keys() []string {
	if c.months != nil {
		return c.months
	}
	return c.cells
}

// groups sütunun yinelenen değerlerine göre dökümdür.
func (c *column) groups(cols []column, total int) string {
	if c.values != nil || c.note != "" {
		return ""
	}
	byKey := map[string][]int{}
	var order []string
	for i, k := range c.keys() {
		if k == "" {
			k = "(boş)"
		}
		if byKey[k] == nil {
			order = append(order, k)
		}
		byKey[k] = append(byKey[k], i)
	}
	if len(order) < 2 || len(order) > maxGroups || len(order) == total {
		return ""
	}
	if c.months != nil {
		slices.Sort(order)
	}
	var b strings.Builder
	title := c.name
	if c.months != nil {
		title += " (ay)"
	}
	fmt.Fprintf(&b, "%s sütununa göre:\n", title)
	for _, k := range order {
		fmt.Fprintf(&b, "- %s: %d satır", short(k), len(byKey[k]))
		for j := range cols {
			if cols[j].values == nil {
				continue
			}
			if t := cols[j].tally(byKey[k]); t.n > 0 {
				fmt.Fprintf(&b, "; %s toplam %s, ortalama %s", cols[j].name, decimal(t.sum), decimal(new(big.Rat).Quo(t.sum, big.NewRat(int64(t.n), 1))))
			}
		}
		b.WriteString("\n")
	}
	return b.String()
}

var monthNames = []string{"ocak", "subat", "mart", "nisan", "mayis", "haziran", "temmuz", "agustos", "eylul", "ekim", "kasim", "aralik"}

// match soruda geçen hücre değerlerine uyan satırları bulur: aynı sütundaki değerlerden biri, farklı sütunların hepsi tutmalıdır.
func match(cols []column, total int, question string, fold func(string) string) (what string, rows []int) {
	asked := " " + strings.Join(strings.FieldsFunc(fold(question), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) }), " ") + " "
	var names []string
	keep := make([]bool, total)
	for i := range keep {
		keep[i] = true
	}
	for _, c := range cols {
		if c.values != nil || c.note != "" {
			continue
		}
		hit := map[string]bool{}
		for _, k := range c.keys() {
			if _, seen := hit[k]; !seen && k != "" {
				if c.months != nil {
					hit[k] = askedMonth(asked, k)
				} else {
					hit[k] = askedValue(asked, fold(k), fold(c.name))
				}
			}
		}
		var values []string
		for k, yes := range hit {
			if yes {
				values = append(values, short(k))
			}
		}
		if len(values) == 0 || len(values) == len(hit) && len(hit) > 1 {
			continue
		}
		slices.Sort(values)
		names = append(names, c.name+" = "+strings.Join(values, " ya da "))
		for i, k := range c.keys() {
			keep[i] = keep[i] && hit[k]
		}
	}
	if len(names) == 0 {
		return "", nil
	}
	for i, yes := range keep {
		if yes {
			rows = append(rows, i)
		}
	}
	if len(rows) == total {
		return "", nil
	}
	return strings.Join(names, ", "), rows
}

// askedValue değerin soruda sözcük başında geçtiğine bakar; Türkçede ek sonda olduğundan sözcüğün sonu serbesttir.
func askedValue(asked, value, title string) bool {
	value = strings.Join(strings.FieldsFunc(value, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) }), " ")
	if value == "" || value == title {
		return false
	}
	if len([]rune(value)) < 4 { // "et" ile "etkinlik" karışmasın
		return strings.Contains(asked, " "+value+" ")
	}
	return strings.Contains(asked, " "+value)
}

func askedMonth(asked, key string) bool {
	year, m, _ := strings.Cut(key, "-")
	n, err := strconv.Atoi(m)
	if err != nil || n < 1 || n > 12 {
		return false
	}
	months, years := false, false
	for _, w := range strings.Fields(asked) {
		if y, err := strconv.Atoi(w[:min(len(w), 4)]); err == nil && y >= 1900 && y < 2200 {
			years = true
		}
		months = months || slices.ContainsFunc(monthNames, func(name string) bool { return strings.HasPrefix(w, name) })
	}
	return (months || years) && (!months || strings.Contains(asked, " "+monthNames[n-1])) && (!years || strings.Contains(asked, " "+year))
}

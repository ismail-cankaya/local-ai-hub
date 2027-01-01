package documents

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"
)

func plain(s string) string {
	return strings.NewReplacer("ı", "i", "ş", "s", "ğ", "g", "ç", "c", "ö", "o", "ü", "u").Replace(strings.ToLower(s))
}

func TestFiguresAreExact(t *testing.T) {
	text := "Tarih;Şehir;Ürün;Tutar\n05.03.2026;Ankara;Kalem;1.250,50\n09.03.2026;İzmir;Defter;100\n11.04.2026;Ankara;Defter;0,10\n12.04.2026;Ankara;Kalem;0,20\nToplam;;;1350,80\n"
	for _, c := range []struct {
		question string
		want     []string
	}{
		{"toplam ne kadar?", []string{"4 veri satırı", "1 toplam satırı hesaba katılmadı", "Tutar: 4 sayı, toplam 1350,8, ortalama 337,7", "en az 0,1 (Ankara)", "en çok 1250,5", "- 2026-03: 2 satır; Tutar toplam 1350,5", "- Kalem: 2 satır; Tutar toplam 1250,7"}},
		{"Ankara'nın nisan toplamı?", []string{"Yalnızca Tarih = 2026-04, Şehir = Ankara olan 2 satır:\n- Tutar: 2 sayı, toplam 0,3,"}},
		{"mart 2025'te ne sattık?", []string{"4 veri satırı"}},
	} {
		got := Figures("satis.csv", []byte(text), c.question, plain)
		for _, w := range c.want {
			if !strings.Contains(got, w) {
				t.Errorf("%s: %q yok:\n%s", c.question, w, got)
			}
		}
	}
	if got := Figures("satis.csv", []byte(text), "mart 2025'te ne sattık?", plain); strings.Contains(got, "Yalnızca") {
		t.Errorf("olmayan yıl eşleşti:\n%s", got)
	}
}

func TestFiguresRefuseWhatIsUnclear(t *testing.T) {
	for name, c := range map[string]struct{ text, want, not string }{
		"iki türlü okunan":              {"ad,tutar\na,1.250\nb,2.500\n", "hesaplanmadı", "toplam"},
		"ayracı başka sütun belli eder": {"ad,tutar,oran\na,1.250,0.5\nb,2.500,1.75\n", "toplam 3,75", "hesaplanmadı"},
		"bin ayracı":                    {"ad;tutar\na;1.250\nb;2.500\n", "toplam 3750", "hesaplanmadı"},
		"kimlik toplanmaz":              {"ad,tel\na,0532111\nb,0533222\n", "2 veri satırı", "tel:"},
		"yazı karışık":                  {"ad,puan\na,1\nb,2\nc,3\nd,4\ne,yok\n", "sayı olmayan 1 hücre atlandı", "hesaplanmadı"},
		"para ve eksi":                  {"ad;tutar\na;₺1.000,00\nb;(250,00) TL\n", "toplam 750", "hesaplanmadı"},
		"başlıksız":                     {"1,2\n3,4\n", "1. sütun: 2 sayı, toplam 4", "başlık sayılmadı"},
	} {
		got := Figures("a.csv", []byte(c.text), "", plain)
		if !strings.Contains(got, c.want) || strings.Contains(got, c.not) {
			t.Errorf("%s:\n%s", name, got)
		}
	}
	for _, name := range []string{"a.txt", "a.json"} {
		if got := Figures(name, []byte("a,b\n1,2\n"), "", plain); got != "" {
			t.Errorf("%s: %q", name, got)
		}
	}
}

func TestFiguresReadEveryRow(t *testing.T) {
	var b strings.Builder
	b.WriteString("no,tutar\n")
	sum := 0
	for i := range 20000 {
		n := rand.IntN(100000)
		sum += n
		fmt.Fprintf(&b, "k%d,%d\n", i, n)
	}
	if got := Figures("a.csv", []byte(b.String()), "", plain); !strings.Contains(got, fmt.Sprintf("toplam %d,", sum)) || len([]rune(got)) > maxFigures {
		t.Fatalf("%d yok: %s", sum, got)
	}
}

func TestFiguresFromExcel(t *testing.T) {
	f := excelize.NewFile()
	date, _ := f.NewStyle(&excelize.Style{NumFmt: 14})
	for i, row := range [][]any{{"Satış raporu"}, {"Tarih", "Bölge", "Tutar"}, {46082, "Ege", 10.25}, {46113, "Ege", 20.5}, {46114, "Marmara", 5}} {
		_ = f.SetSheetRow("Sheet1", fmt.Sprintf("A%d", i+1), &row)
	}
	_ = f.SetCellStyle("Sheet1", "A3", "A5", date)
	data, err := f.WriteToBuffer()
	if err != nil {
		t.Fatal(err)
	}
	got := Figures("a.xlsx", data.Bytes(), "ege toplamı", plain)
	for _, want := range []string{"3 veri satırı", "Tutar: 3 sayı, toplam 35,75", "Yalnızca Bölge = Ege olan 2 satır:\n- Tutar: 2 sayı, toplam 30,75", "- 2026-04: 2 satır"} {
		if !strings.Contains(got, want) {
			t.Errorf("%q yok:\n%s", want, got)
		}
	}
}

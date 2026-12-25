package documents

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"
)

func read(t *testing.T, name string, data []byte) []Part {
	t.Helper()
	parts, err := Extract(context.Background(), name, data)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return parts
}

func sample(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestPDFKeepsPageNumbers(t *testing.T) {
	parts := read(t, "Ders.PDF", sample(t, "elli-sayfa.pdf"))
	if len(parts) != 50 || parts[36].Label != "sayfa 37" || !strings.Contains(parts[36].Text, "Işığın kırılma ölçümü 37") {
		t.Fatalf("%d %+v", len(parts), parts[36])
	}
}

func TestScannedAndBrokenPDFAreReported(t *testing.T) {
	if _, err := Extract(context.Background(), "a.pdf", sample(t, "bos.pdf")); !errors.Is(err, ErrNoText) {
		t.Fatalf("taranmış: %v", err)
	}
	if _, err := Extract(context.Background(), "a.pdf", []byte("%PDF-1.4 bozuk")); !errors.Is(err, ErrBroken) {
		t.Fatalf("bozuk: %v", err)
	}
	// Bozuk dosyadan sonra okuyucu çalışmayı sürdürür.
	read(t, "b.pdf", sample(t, "elli-sayfa.pdf"))
}

func docx(t *testing.T, body string) []byte {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	w, _ := z.Create("word/document.xml")
	_, _ = w.Write([]byte(`<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>` + body + `</w:body></w:document>`))
	z.Close()
	return b.Bytes()
}

func TestWordTextAndTables(t *testing.T) {
	parts := read(t, "a.docx", docx(t, `<w:p><w:r><w:t>Bir</w:t></w:r><w:r><w:tab/><w:t xml:space="preserve">inci </w:t></w:r></w:p>
		<w:tbl><w:tr><w:tc><w:p><w:r><w:t>Ad</w:t></w:r></w:p></w:tc><w:tc><w:p><w:r><w:t>Yaş</w:t></w:r></w:p></w:tc></w:tr></w:tbl>
		<w:p><w:r><w:delText>silinmiş</w:delText></w:r></w:p>`))
	if len(parts) != 1 || parts[0].Label != "bölüm 1" || parts[0].Text != "Bir\tinci\nAd | Yaş" {
		t.Fatalf("%q", parts)
	}
}

func TestExcelRowsKeepSheetAndHeader(t *testing.T) {
	f := excelize.NewFile()
	_ = f.SetSheetName("Sheet1", "Satış")
	for i := range 100 {
		cell, _ := excelize.CoordinatesToCellName(1, i+1)
		row := []any{"Ankara", i}
		if i == 0 {
			row = []any{"Şehir", "Adet"}
		}
		_ = f.SetSheetRow("Satış", cell, &row)
	}
	b, _ := f.WriteToBuffer()
	parts := read(t, "a.xlsx", b.Bytes())
	if len(parts) != 3 || parts[1].Label != "Satış, satır 41-80" || !strings.HasPrefix(parts[1].Text, "Şehir | Adet\nAnkara | 40") {
		t.Fatalf("%d %+v", len(parts), parts)
	}
}

func TestTextEncodingsAndLines(t *testing.T) {
	if p := read(t, "a.txt", []byte("\xde\xfeik \xe7ay")); p[0].Text != "Şşik çay" {
		t.Fatalf("eski Türkçe kodlama: %q", p[0].Text)
	}
	if p := read(t, "a.txt", []byte("\xff\xfeI\x00\x31\x01")); p[0].Text != "Iı" {
		t.Fatalf("UTF-16: %q", p[0].Text)
	}
	p := read(t, "main.go", []byte(strings.Repeat("satır\n", 130)))
	if len(p) != 3 || p[2].Label != "satır 121-130" {
		t.Fatalf("%+v", p)
	}
}

func TestVeryLongLineIsSplit(t *testing.T) {
	for _, p := range read(t, "a.json", []byte(strings.Repeat("çöp ", 5000))) {
		if n := len([]rune(p.Text)); n > MaxPart {
			t.Fatalf("parça çok uzun: %d", n)
		}
	}
}

func TestUnreadableFiles(t *testing.T) {
	for name, c := range map[string]struct {
		data []byte
		want error
	}{
		"a.exe":  {[]byte("MZ\x00\x01"), ErrUnsupported},
		"a.doc":  {[]byte("\xd0\xcf\x11\xe0\x00"), ErrUnsupported},
		"a.txt":  {[]byte("  \n"), ErrNoText},
		"a.docx": {[]byte("zip değil"), ErrBroken},
		"a.xlsx": {[]byte("zip değil"), ErrBroken},
		"b.docx": {docx(t, `<w:p><w:r><w:t>`+strings.Repeat(" ", maxUnzipped+1)+`</w:t></w:r></w:p>`), ErrTooBig},
	} {
		if _, err := Extract(context.Background(), name, c.data); !errors.Is(err, c.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

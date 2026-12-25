package documents

import (
	"bytes"
	"encoding/csv"
	"path/filepath"
	"slices"
	"strings"

	"github.com/xuri/excelize/v2"
)

// Table Python'a verilecek dosyadır.
type Table struct {
	Name string
	Data []byte
}

func isExcel(ext string) bool { return ext == ".xlsx" || ext == ".xlsm" }

// Tabular dosyanın aslının saklanıp saklanmayacağını söyler.
func Tabular(name string) bool {
	ext := strings.ToLower(filepath.Ext(name))
	return isExcel(ext) || slices.Contains([]string{".csv", ".tsv", ".json"}, ext)
}

// Tables dosyayı Python'un okuyacağı hale getirir: metin UTF-8 olur, Excel'in her sayfası ayrıca CSV olarak gelir.
func Tables(name string, data []byte) ([]Table, error) {
	ext := filepath.Ext(name)
	if !isExcel(strings.ToLower(ext)) {
		text, err := decode(data)
		return []Table{{name, []byte(text)}}, err
	}
	if _, err := openZip(data); err != nil {
		return nil, err
	}
	f, err := excelize.OpenReader(bytes.NewReader(data), excelize.Options{UnzipSizeLimit: maxUnzipped, UnzipXMLSizeLimit: maxUnzipped, RawCellValue: true})
	if err != nil {
		return nil, ErrBroken
	}
	defer f.Close()
	out, base := []Table{{name, data}}, strings.TrimSuffix(name, ext)
	sheets := f.GetSheetList()
	for _, sheet := range sheets {
		rows, err := f.GetRows(sheet)
		if err != nil || len(rows) == 0 {
			continue
		}
		width := 0
		for _, r := range rows {
			width = max(width, len(r))
		}
		var b bytes.Buffer
		w := csv.NewWriter(&b)
		for _, r := range rows {
			if err := w.Write(append(r, make([]string, width-len(r))...)); err != nil {
				return nil, err
			}
		}
		w.Flush()
		table := base + ".csv"
		if len(sheets) > 1 {
			table = base + "-" + sheet + ".csv"
		}
		out = append(out, Table{table, b.Bytes()})
	}
	return out, nil
}

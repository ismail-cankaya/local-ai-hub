package voice

import (
	"golang.org/x/sys/windows"
)

// ansi metni, argümanlarını Windows'un eski kod sayfasıyla okuyan programa hazırlar: program kendi
// çevrimini yapınca elinde metnin UTF-8 baytları kalır. Harfleri olduğu gibi vermek Türkçeyi bozardı.
func ansi(text string) (string, error) {
	raw := []byte(text)
	if len(raw) == 0 {
		return "", nil
	}
	wide := make([]uint16, len(raw)+1)
	n, err := windows.MultiByteToWideChar(windows.GetACP(), 0, &raw[0], int32(len(raw)), &wide[0], int32(len(wide)))
	if err != nil {
		return "", err
	}
	return windows.UTF16ToString(wide[:n]), nil
}

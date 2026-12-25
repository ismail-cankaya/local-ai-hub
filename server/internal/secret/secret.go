// Package secret anahtarları Windows'un kullanıcıya bağlı veri korumasıyla şifreler (ADR-0019).
package secret

import (
	"encoding/base64"
	"errors"
	"unsafe"

	"golang.org/x/sys/windows"
)

func Protect(text string) (string, error) {
	out, err := crypt([]byte(text), func(in, out *windows.DataBlob) error {
		return windows.CryptProtectData(in, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, out)
	})
	return base64.StdEncoding.EncodeToString(out), err
}

func Reveal(protected string) (string, error) {
	raw, err := base64.StdEncoding.DecodeString(protected)
	if err != nil {
		return "", err
	}
	out, err := crypt(raw, func(in, out *windows.DataBlob) error {
		return windows.CryptUnprotectData(in, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, out)
	})
	return string(out), err
}

func crypt(data []byte, fn func(in, out *windows.DataBlob) error) ([]byte, error) {
	if len(data) == 0 {
		return nil, errors.New("boş veri")
	}
	in := windows.DataBlob{Size: uint32(len(data)), Data: &data[0]}
	var out windows.DataBlob
	if err := fn(&in, &out); err != nil {
		return nil, err
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	return append([]byte(nil), unsafe.Slice(out.Data, out.Size)...), nil
}

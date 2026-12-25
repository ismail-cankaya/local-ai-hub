package documents

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/klippa-app/go-pdfium"
	pdferr "github.com/klippa-app/go-pdfium/errors"
	"github.com/klippa-app/go-pdfium/requests"
	"github.com/klippa-app/go-pdfium/webassembly"
)

const pdfTimeout = time.Minute

// pdfPool ilk PDF'te hazırlanır; her dosya yeni bir kapalı ortamda açılır.
var pdfPool = sync.OnceValues(func() (pdfium.Pool, error) {
	return webassembly.Init(webassembly.Config{MaxTotal: 1})
})

func readPDF(ctx context.Context, data []byte) ([]Part, error) {
	pool, err := pdfPool()
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, pdfTimeout)
	defer cancel()
	in, err := pool.GetInstanceWithContext(ctx)
	if err != nil {
		return nil, err
	}
	type result struct {
		parts []Part
		err   error
	}
	done := make(chan result, 1)
	go func() {
		defer func() {
			if p := recover(); p != nil {
				done <- result{nil, ErrBroken}
			}
		}()
		parts, err := pdfPages(ctx, in, data)
		done <- result{parts, err}
	}()
	select {
	case r := <-done:
		_ = in.Close()
		return r.parts, r.err
	case <-ctx.Done(): // takılan dosya ortamıyla birlikte kapatılır
		_ = in.Kill()
		return nil, ErrBroken
	}
}

func pdfPages(ctx context.Context, in pdfium.Pdfium, data []byte) ([]Part, error) {
	doc, err := in.OpenDocument(&requests.OpenDocument{File: &data})
	if errors.Is(err, pdferr.ErrPassword) {
		return nil, ErrLocked
	}
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrBroken, err)
	}
	count, err := in.FPDF_GetPageCount(&requests.FPDF_GetPageCount{Document: doc.Document})
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrBroken, err)
	}
	var parts []Part
	for i := range count.PageCount {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		page, err := in.GetPageText(&requests.GetPageText{Page: requests.Page{ByIndex: &requests.PageByIndex{Document: doc.Document, Index: i}}})
		if err != nil {
			continue // tek bozuk sayfa kalanını engellemez
		}
		parts = append(parts, Part{fmt.Sprintf("sayfa %d", i+1), page.Text})
	}
	return parts, nil
}

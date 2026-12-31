// Package knowledge klasörleri dizinler ve sorularla ilgili bölümleri bulur (ADR-0016).
package knowledge

import (
	"cmp"
	"context"
	"encoding/binary"
	"errors"
	"io/fs"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/documents"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/engine"
	"github.com/ismail-cankaya/local-ai-hub/server/internal/store"
)

var (
	ErrFolderMissing  = errors.New("klasöre ulaşılamıyor")
	ErrFolderTooBroad = errors.New("klasör çok geniş")
)

const (
	partSize  = 1200 // arama bölümünün en çok karakteri
	maxItems  = 5000
	batch     = 16
	interval  = time.Minute
	candidate = 40          // her aramadan alınan aday
	minCosine = 0.42        // altındaki anlam benzerliği ilgisiz sayılır; bge-m3 ile Türkçe sorularda ölçüldü (ADR-0016)
	embedWait = time.Minute // sohbet modeli yüklüyken gömme modelinin açılması 20 saniyeyi buluyor
)

var known = map[string]bool{}

func init() {
	for _, ext := range strings.Fields(".pdf .docx .xlsx .xlsm .txt .md .csv .tsv .tex .rst .json .yaml .yml .toml .xml .html .css .js .jsx .ts .tsx .go .py .java .kt .cs .cpp .c .h .rs .php .rb .swift .dart .sql .sh .ps1") {
		known[ext] = true
	}
}

type Models interface {
	Models(context.Context) ([]engine.Model, error)
}

type Index struct {
	store     *store.Store
	engine    Models
	exclusive func(context.Context, func() error) error
	mu        sync.Mutex // aynı anda tek eşitleme
	wake      chan struct{}
}

// New dizini kurar; exclusive gömme işini ekran kartı sırasına sokar.
func New(s *store.Store, e Models, exclusive func(context.Context, func() error) error) *Index {
	return &Index{store: s, engine: e, exclusive: exclusive, wake: make(chan struct{}, 1)}
}

// Run klasörleri dakikada bir ve Wake çağrılınca eşitler.
func (x *Index) Run(ctx context.Context) {
	tick := time.NewTicker(interval)
	defer tick.Stop()
	for {
		x.Sync(ctx)
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		case <-x.wake:
		}
	}
}

func (x *Index) Wake() {
	select {
	case x.wake <- struct{}{}:
	default:
	}
}

func (x *Index) Sync(ctx context.Context) {
	x.mu.Lock()
	defer x.mu.Unlock()
	list, err := x.store.FolderCollections(ctx)
	if err != nil {
		slog.Error("bilgi havuzları okunamadı", "hata", err)
		return
	}
	for _, c := range list {
		code := ""
		if err := x.syncFolder(ctx, c); errors.Is(err, ErrFolderMissing) {
			code = "folder_missing"
		} else if err != nil && ctx.Err() == nil {
			slog.Error("klasör eşitlenemedi", "havuz", c.ID, "hata", err)
			code = "internal"
		}
		if ctx.Err() != nil {
			return
		}
		if err := x.store.CollectionSynced(ctx, c.ID, code); err != nil {
			slog.Error("eşitleme kaydedilemedi", "hata", err)
		}
	}
	if err := x.embed(ctx); err != nil && ctx.Err() == nil {
		slog.Warn("anlam araması hazırlanamadı", "hata", err)
	}
}

func (x *Index) syncFolder(ctx context.Context, c store.Collection) error {
	found, err := Scan(c.Folder)
	if err != nil {
		return err
	}
	items, err := x.store.ListItems(ctx, c.UserID, c.ID)
	if err != nil {
		return err
	}
	old := map[string]store.Item{}
	for _, i := range items {
		if i.Path != "" {
			old[i.Path] = i
		}
	}
	for path, now := range found {
		was := old[path]
		delete(old, path)
		if was.ID != "" && was.Size == now.Size && was.ModifiedAt == now.ModifiedAt {
			continue
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		now.ID = was.ID
		parts, data, err := ReadFile(ctx, filepath.Join(c.Folder, filepath.FromSlash(path)), now.Size)
		if err != nil {
			now.ErrorCode = documents.Code(err)
		}
		if _, err := x.store.PutItem(ctx, c.UserID, c.ID, now, parts, data); err != nil {
			return err
		}
	}
	for _, gone := range old {
		if err := x.store.DeleteItem(ctx, c.UserID, c.ID, gone.ID); err != nil {
			return err
		}
	}
	return nil
}

// Scan klasördeki okunabilir dosyaları listeler; bağlantıları izlemez.
func Scan(root string) (map[string]store.Item, error) {
	if info, err := os.Stat(root); err != nil || !info.IsDir() {
		return nil, ErrFolderMissing
	}
	out := map[string]store.Item{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			if path == root {
				return ErrFolderMissing
			}
			return nil // okunamayan alt klasör kalanını engellemez
		}
		if path != root && skipped(d.Name()) {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() || !known[strings.ToLower(filepath.Ext(path))] {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return nil
		}
		out[filepath.ToSlash(rel)] = store.Item{Path: filepath.ToSlash(rel), Name: d.Name(), Size: info.Size(), ModifiedAt: info.ModTime().UnixMilli()}
		if len(out) >= maxItems {
			return fs.SkipAll
		}
		return nil
	})
	return out, err
}

func skipped(name string) bool {
	return strings.HasPrefix(name, ".") || strings.HasPrefix(name, "$") || strings.HasPrefix(name, "~$") || name == "node_modules" || name == "AppData"
}

// ReadFile bölümleri, tablo dosyasıysa aslını da verir.
func ReadFile(ctx context.Context, path string, size int64) (parts []store.FilePart, original []byte, err error) {
	if size > documents.MaxBytes {
		return nil, nil, documents.ErrTooBig
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, documents.ErrBroken
	}
	if documents.Tabular(path) {
		original = data
	}
	parts, err = Parts(ctx, filepath.Base(path), data)
	return parts, original, err
}

// Parts dosyayı arama boyundaki bölümlere ayırır.
func Parts(ctx context.Context, name string, data []byte) ([]store.FilePart, error) {
	parts, err := documents.Extract(ctx, name, data)
	if err != nil {
		return nil, err
	}
	var out []store.FilePart
	for _, p := range documents.Split(parts, partSize) {
		out = append(out, store.FilePart{Label: p.Label, Text: p.Text})
	}
	return out, nil
}

// CheckFolder yeni bir havuzun klasörünü denetler.
func CheckFolder(folder string) error {
	if !filepath.IsAbs(folder) {
		return ErrFolderMissing
	}
	folder = filepath.Clean(folder)
	if filepath.Dir(folder) == folder {
		return ErrFolderTooBroad
	}
	if home, err := os.UserHomeDir(); err == nil && strings.EqualFold(folder, filepath.Clean(home)) {
		return ErrFolderTooBroad
	}
	if info, err := os.Stat(folder); err != nil || !info.IsDir() {
		return ErrFolderMissing
	}
	return nil
}

// embedder kurulu gömme modelini bulur; yoksa ad boştur ve yalnızca kelime araması yapılır.
func (x *Index) embedder(ctx context.Context) (engine.Embedder, string) {
	e, ok := x.engine.(engine.Embedder)
	if !ok {
		return nil, ""
	}
	models, err := x.engine.Models(ctx)
	if err != nil {
		return nil, ""
	}
	for _, m := range models {
		if m.Embedding {
			return e, m.Name
		}
	}
	return nil, ""
}

func (x *Index) embed(ctx context.Context) error {
	e, model := x.embedder(ctx)
	if model == "" {
		return nil
	}
	for {
		parts, err := x.store.Unembedded(ctx, model, batch)
		if err != nil || len(parts) == 0 {
			return err
		}
		texts := make([]string, len(parts))
		for i, p := range parts {
			texts[i] = p.Name + "\n" + p.Text
		}
		var vectors [][]float32
		err = x.exclusive(ctx, func() (err error) {
			vectors, err = e.Embed(ctx, model, texts)
			return err
		})
		if err != nil {
			return err
		}
		if len(vectors) != len(parts) {
			return errors.New("gömme modeli eksik cevap verdi")
		}
		for i, v := range vectors {
			if err := x.store.SaveVector(ctx, parts[i].PartID, model, encode(normalize(v))); err != nil {
				return err
			}
		}
	}
}

// Search soruyla en ilgili bölümleri, en uygunu başta döner. Ekran kartı sırasını çağıran tutar.
func (x *Index) Search(ctx context.Context, userID string, collections []string, question string) ([]store.PartHit, error) {
	words := store.Keywords(question)
	byWord, err := x.store.SearchWords(ctx, userID, collections, words, candidate)
	if err != nil {
		return nil, err
	}
	byWord = slices.DeleteFunc(byWord, func(h store.PartHit) bool { return coverage(h.Text, words) < need(words) })
	byMeaning, err := x.searchMeaning(ctx, userID, collections, question)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		slog.Warn("anlam araması yapılamadı, kelime araması kullanıldı", "hata", err)
	}

	type scored struct {
		hit   store.PartHit
		score float64
	}
	all := map[int64]*scored{}
	for _, list := range [][]store.PartHit{byWord, byMeaning} {
		for rank, h := range list {
			s := all[h.PartID]
			if s == nil {
				s = &scored{hit: h}
				if len(words) > 0 {
					s.score = 0.03 * float64(coverage(h.Text, words)) / float64(len(words))
				}
				all[h.PartID] = s
			}
			s.score += 1 / float64(60+rank)
		}
	}
	list := make([]*scored, 0, len(all))
	for _, s := range all {
		list = append(list, s)
	}
	slices.SortFunc(list, func(a, b *scored) int {
		return cmp.Or(cmp.Compare(b.score, a.score), cmp.Compare(a.hit.PartID, b.hit.PartID))
	})
	out := make([]store.PartHit, len(list))
	for i, s := range list {
		out[i] = s.hit
	}
	return out, nil
}

// need bölümde bulunması gereken en az kelime sayısıdır.
func need(words []string) int {
	if len(words) > 3 {
		return 2
	}
	return 1
}

func coverage(text string, words []string) (n int) {
	tokens := store.Words(text)
	for _, w := range words {
		if slices.ContainsFunc(tokens, func(t string) bool { return t == w || len(w) > 2 && strings.HasPrefix(t, w) }) {
			n++
		}
	}
	return n
}

func (x *Index) searchMeaning(ctx context.Context, userID string, collections []string, question string) ([]store.PartHit, error) {
	e, model := x.embedder(ctx)
	if model == "" {
		return nil, nil
	}
	ctx, cancel := context.WithTimeout(ctx, embedWait)
	defer cancel()
	vectors, err := e.Embed(ctx, model, []string{question})
	if err != nil {
		return nil, err
	}
	if len(vectors) != 1 {
		return nil, errors.New("gömme modeli eksik cevap verdi")
	}
	q := normalize(vectors[0])
	type near struct {
		id  int64
		cos float32
	}
	var best []near
	err = x.store.EachVector(ctx, userID, collections, model, func(id int64, raw []byte) {
		if c := dot(q, raw); c >= minCosine {
			best = append(best, near{id, c})
		}
	})
	if err != nil {
		return nil, err
	}
	slices.SortFunc(best, func(a, b near) int { return cmp.Compare(b.cos, a.cos) })
	ids := []int64{}
	for _, n := range best[:min(len(best), candidate)] {
		ids = append(ids, n.id)
	}
	return x.store.PartsByID(ctx, userID, collections, ids)
}

func normalize(v []float32) []float32 {
	var sum float64
	for _, f := range v {
		sum += float64(f) * float64(f)
	}
	if sum == 0 {
		return v
	}
	n := float32(1 / math.Sqrt(sum))
	out := make([]float32, len(v))
	for i, f := range v {
		out[i] = f * n
	}
	return out
}

func encode(v []float32) []byte {
	b := make([]byte, 0, len(v)*4)
	for _, f := range v {
		b = binary.LittleEndian.AppendUint32(b, math.Float32bits(f))
	}
	return b
}

func dot(q []float32, raw []byte) (sum float32) {
	if len(raw) != len(q)*4 {
		return 0
	}
	for i, f := range q {
		sum += f * math.Float32frombits(binary.LittleEndian.Uint32(raw[i*4:]))
	}
	return sum
}

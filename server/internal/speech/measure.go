package speech

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"
)

const resultsKey = "speech_results"

// Sentences modelleri karşılaştırmak için okunur: günlük konuşma, sayı, özel ad ve teknik terim.
var Sentences = []string{
	"Yarın sabah dokuzda dişçiye gideceğim, bana bir saat önce hatırlatır mısın?",
	"Kadıköy'den Beşiktaş'a vapurla geçmek yirmi beş dakika sürüyor.",
	"Sunucuyu yeniden başlatınca veritabanı bağlantısı kopuyor, günlük kayıtlarına bakalım.",
	"Işığı söndürüp ağır ağır merdivenden indi, çünkü asansör çalışmıyordu.",
	"Toplam tutar bin iki yüz kırk lira, bunun üçte birini peşin ödedik.",
	"Projeyi üç dala ayırdım, önce testleri yazıyorum, sonra kodu birleştiriyorum.",
	"Çocuklar bahçede oynarken gökyüzü birden karardı ve şiddetli bir yağmur başladı.",
	"Bu cümleyi hızlıca söylüyorum ki sözcükler birbirine karışsın ama anlam değişmesin.",
}

type Result struct {
	Model        string    `json:"model"`
	ErrorRate    float64   `json:"errorRate"` // yanlış sözcüklerin oranı
	Seconds      float64   `json:"seconds"`   // yazıya dökme süresi
	AudioSeconds float64   `json:"audioSeconds"`
	Heard        []Heard   `json:"heard"`
	At           time.Time `json:"at"`
}

type Heard struct {
	Sentence int    `json:"sentence"`
	Text     string `json:"text"`
}

type Sentence struct {
	Text     string `json:"text"`
	Recorded bool   `json:"recorded"`
}

type State struct {
	Ready     bool       `json:"ready"`
	Model     string     `json:"model"`
	Sentences []Sentence `json:"sentences"`
	Results   []Result   `json:"results"`
}

func (s *Service) State(ctx context.Context) (State, error) {
	id, err := s.Model(ctx)
	if err != nil {
		return State{}, err
	}
	out := State{Ready: s.Ready(ctx), Model: id}
	for i, text := range Sentences {
		_, err := os.Stat(s.recording(i))
		out.Sentences = append(out.Sentences, Sentence{text, err == nil})
	}
	out.Results, err = s.results(ctx)
	return out, err
}

func (s *Service) recording(n int) string { return filepath.Join(s.dir, fmt.Sprintf("%d.wav", n)) }

// Record cümlenin kaydını saklar; boş ses kaydı siler.
func (s *Service) Record(n int, wav []byte) error {
	if n < 0 || n >= len(Sentences) {
		return ErrAudio
	}
	if len(wav) == 0 {
		return remove(s.recording(n))
	}
	if _, err := duration(wav); err != nil {
		return err
	}
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return err
	}
	return os.WriteFile(s.recording(n), wav, 0o600)
}

// Measure kayıtların hepsini verilen modelle yazıya döker ve hata oranını saklar.
func (s *Service) Measure(ctx context.Context, id string) (Result, error) {
	r := Result{Model: id, Heard: []Heard{}, At: time.Now()}
	var wrong, all int
	for i, said := range Sentences {
		wav, err := os.ReadFile(s.recording(i))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return r, err
		}
		seconds, err := duration(wav)
		if err != nil {
			return r, err
		}
		if len(r.Heard) == 0 { // modelin açılış süresi ölçüme girmesin
			if _, err := s.transcribe(ctx, id, wav); err != nil {
				return r, err
			}
		}
		begin := time.Now()
		text, err := s.transcribe(ctx, id, wav)
		if err != nil {
			return r, err
		}
		r.Seconds += time.Since(begin).Seconds()
		r.AudioSeconds += seconds
		w, n := wordErrors(said, text)
		wrong, all = wrong+w, all+n
		r.Heard = append(r.Heard, Heard{i, text})
	}
	if len(r.Heard) == 0 {
		return r, ErrNoRecordings
	}
	r.ErrorRate = float64(wrong) / float64(all)
	old, err := s.results(ctx)
	if err != nil {
		return r, err
	}
	kept := []Result{r}
	for _, o := range old {
		if o.Model != id {
			kept = append(kept, o)
		}
	}
	raw, err := json.Marshal(kept)
	if err != nil {
		return r, err
	}
	return r, s.store.SetSetting(ctx, resultsKey, string(raw))
}

func (s *Service) results(ctx context.Context) ([]Result, error) {
	out := []Result{}
	raw, err := s.store.Setting(ctx, resultsKey)
	if err != nil || raw == "" {
		return out, err
	}
	return out, json.Unmarshal([]byte(raw), &out)
}

// words harf büyüklüğünü ve noktalamayı ayıklar; model bunları farklı yazınca hata sayılmaz.
func words(text string) []string {
	return strings.Fields(strings.Map(func(r rune) rune {
		switch {
		case unicode.IsLetter(r), unicode.IsDigit(r):
			return r
		case r == '\'' || r == '’':
			return -1
		default:
			return ' '
		}
	}, strings.ToLowerSpecial(unicode.TurkishCase, text)))
}

// wordErrors eklenen, silinen ve değişen sözcükleri sayar.
func wordErrors(said, heard string) (wrong, all int) {
	a, b := words(said), words(heard)
	row := make([]int, len(b)+1)
	for j := range row {
		row[j] = j
	}
	for i, x := range a {
		diagonal := row[0]
		row[0] = i + 1
		for j, y := range b {
			cost := diagonal
			if x != y {
				cost = 1 + min(diagonal, row[j], row[j+1])
			}
			diagonal, row[j+1] = row[j+1], cost
		}
	}
	return row[len(b)], len(a)
}

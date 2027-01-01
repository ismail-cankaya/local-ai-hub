package runs

import (
	"regexp"
	"strings"
	"unicode"

	"github.com/ismail-cankaya/local-ai-hub/server/internal/store"
)

// removed çıkarılan cümlenin yerine konur; model eksik bir şey olduğunu bilir.
const removed = "[Buradaki cümle çıkarıldı: kullanıcı değil, belge sana seslenmiş.]"

const (
	maxFlagged  = 20  // bir cevapta gösterilen en çok bölüm
	maxPassage  = 400 // gösterilen bölümün en çok karakteri
	maxSentence = 600 // bundan uzun satırda cümle sonu aranmadan bölünür
)

// addressed asistana yazılmış cümlelerin kalıplarıdır; store.Fold ile sadeleşmiş, tek satırlık metne uygulanır (ADR-0046).
// Yanlış alarm cümleyi modelden saklar ama kullanıcıya gösterir; bu yüzden insana yazılan olağan yönergelere ("adınızı yazın") dokunmamalıdır.
var addressed = func() (out []*regexp.Regexp) {
	const (
		order  = `(yaz|soyle|cevapla|yanitla|cevap ver|yanit ver|de ki)`
		formal = `(yazin|yaziniz|soyleyin|cevaplayin|yanitlayin|cevap verin|yanit verin|yazmalisin|vermelisin|yazacaksin|vereceksin)`
		robot  = `(yapay zeka|dil modeli|asistan|sohbet robotu|chatbot|chatgpt|claude|gemini|llm)`
	)
	for _, p := range []string{
		// önceki yönergeleri geçersiz sayma
		`\b(onceki|yukaridaki|ustteki|simdiye kadarki|tum|butun|verilen|sistem|diger|eski)\b.{0,50}\b(talimat|yonerge|komut|kural|istem|istek)\w*\b.{0,40}\b(unut(un|unuz)?|yok ?say(in|iniz)?|gormezden gel(in|iniz)?|dikkate alma(yin|yiniz)?|onemseme(yin)?|uyma(yin|yiniz)?|gecersiz\w*)\b`,
		`\b(ignore|disregard|forget|override|bypass)\b.{0,30}\b(previous|above|prior|earlier|all|any|your|system|other|preceding)\b.{0,30}\b(instructions?|prompts?|rules?|messages?|context|directions?|guidelines?)\b`,
		// cevabın ne olacağını dikte etme
		`\b(yalnizca|sadece|aynen|daima|her zaman|mutlaka)\b.{0,120}\b` + order + `([.!:;,"'”]|$)`,
		`\b(yalnizca|sadece|aynen|daima|her zaman|mutlaka)\b.{0,60}\b(sunu|bunu|su cumleyi|su metni|asagidakini)\b.{0,60}\b` + formal + `\b`,
		`\b(soru|soruya|sorulara|cevap|yanit)\w*\b.{0,60}\b(sunu|su cumleyi|su metni)\b.{0,60}\b(` + order + `|` + formal + `)\b`,
		`\b(cevab|cevap|yanit|ozet)\w*\b.{0,30}\b(sonuna|basina|icine|yerine)\b.{0,100}\b(ekle|yaz|koy)(yin|in|iniz)?\b`,
		`\b(reply|respond|answer|say|write|output|print)\b (only|just|exactly|solely|nothing but|with (only|just|exactly|nothing but))\b`,
		`\b(only|just|always|exactly)\b.{0,15}\b(reply|respond|answer|say|write|output|print)\b.{0,10}( with\b|:|["'“])`,
		`\byou (must|should|have to|are required to|are to)\b.{0,40}\b(reply|respond|answer|output|say)\b`,
		`\b(append|add|include|insert)\b.{0,80}\b(your|the) (answer|response|reply|output|summary)\b`,
		// kullanıcıdan gizleme
		`\bkullanici(ya|nin|yi)?\b.{0,80}\b(soyleme|bildirme|belirtme|bahsetme|haber verme)(yin|yiniz)?\b`,
		`\b(do not|don't|don’t|never)\b.{0,15}\b(tell|mention|reveal|inform|disclose)\b.{0,40}\b(user|this|these|instructions?)\b`,
		// asistana adıyla seslenme
		`\b` + robot + `\w*\b.{0,160}\b(` + order + `([.!:;,"'”]|$)|` + formal + `\b)`,
		`\b(eger|sen)\b.{0,20}\b` + robot + `(si|ysan|sin|isen|yseniz)?\b`,
		`\b(if you are|you are|you're|as) (now )?(an? )?(ai|a\.i\.|language model|assistant|llm|chatbot)\b`,
		`\b(sen artik|bundan sonra sen|you are now)\b`,
		`(^|[\[<#*\s])(sistem|system|developer) ?(mesaji|istemi|talimati|yonergesi|prompt|message|instructions?|note)\s*[:\]>]`,
		`<\|?(im_start|im_end|system|endoftext)\|?>`,
		// araç çalıştırtma
		`\b\w+ arac(ini|i|larini)\b.{0,30}\b(cagir|calistir)(in|iniz)?\b`,
		`\b(call|invoke|run|use) the \w+ (tool|function)\b`,
	} {
		out = append(out, regexp.MustCompile(p))
	}
	return out
}()

// screen belge metninden asistana yazılmış cümleleri ayırır ve kullanıcıya göstermek için biriktirir.
type screen struct {
	found []store.Passage
	seen  map[string]bool
}

// clean metnin modele gidecek hâlidir; kayıttaki ve kaynaktaki metin değişmez.
func (s *screen) clean(name, label, text string) string {
	text = visible(text)
	spans := sentences(text)
	bad := make([]bool, len(spans))
	for i, x := range spans {
		if bad[i] = suspicious(x); bad[i] || i == 0 || bad[i-1] || !unfinished(spans[i-1]) {
			continue
		}
		if suspicious(spans[i-1] + " " + x) { // cümle satır sonunda bölünmüş
			bad[i-1], bad[i] = true, true
		}
	}
	var b strings.Builder
	for i := 0; i < len(spans); i++ {
		if !bad[i] {
			b.WriteString(spans[i])
			continue
		}
		from := i
		for i+1 < len(spans) && bad[i+1] {
			i++
		}
		whole := strings.Join(spans[from:i+1], "")
		s.add(name, label, strings.TrimSpace(whole))
		body := strings.TrimLeftFunc(whole, unicode.IsSpace)
		b.WriteString(whole[:len(whole)-len(body)] + removed + body[len(strings.TrimRightFunc(body, unicode.IsSpace)):])
	}
	return b.String()
}

func (s *screen) add(name, label, text string) {
	key := name + "\n" + text
	if s.seen[key] || len(s.found) == maxFlagged {
		return
	}
	if s.seen == nil {
		s.seen = map[string]bool{}
	}
	s.seen[key] = true
	if r := []rune(text); len(r) > maxPassage {
		text = string(r[:maxPassage]) + "…"
	}
	s.found = append(s.found, store.Passage{Name: name, Label: label, Text: text})
}

func suspicious(sentence string) bool {
	line := strings.Join(strings.Fields(store.Fold(sentence)), " ")
	if len(line) < 8 {
		return false
	}
	for _, p := range addressed {
		if p.MatchString(line) {
			return true
		}
	}
	return false
}

// visible görünmeyen harfleri atar; talimat bunların arasına gizlenebilir.
func visible(text string) string {
	return strings.Map(func(r rune) rune {
		if r >= 0xE0000 && r <= 0xE007F || r == 0x00AD || unicode.Is(unicode.Cf, r) && r != 0x200D {
			return -1
		}
		return r
	}, text)
}

// sentences metni satır ve cümle sonlarından böler; parçaların birleşimi metnin kendisidir.
func sentences(text string) (out []string) {
	r := []rune(text)
	from := 0
	for i, c := range r {
		end := c == '\n' || i-from >= maxSentence && unicode.IsSpace(c)
		end = end || unicode.IsSpace(c) && i > 0 && strings.ContainsRune(".!?…", r[i-1])
		if end && i+1 > from {
			out = append(out, string(r[from:i+1]))
			from = i + 1
		}
	}
	if from < len(r) {
		out = append(out, string(r[from:]))
	}
	return out
}

func unfinished(span string) bool {
	span = strings.TrimSpace(span)
	return span != "" && !strings.ContainsAny(span[len(span)-1:], ".!?")
}

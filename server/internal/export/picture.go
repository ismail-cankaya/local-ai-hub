package export

import "fmt"

// Picture belgeye gömülen görseldir; Kind png ya da jpeg.
type Picture struct {
	Kind          string
	Data          []byte
	Width, Height int
}

// Pictures metindeki görsel adresinin karşılığını verir; gösterilmeyecekse nil. Dışarıdan görsel indirilmez.
type Pictures func(address string) *Picture

const maxPictures = 60

// limited aynı görseli bir kez okur; sınırdan sonrakilerin yalnızca açıklaması kalır.
func limited(find Pictures) Pictures {
	seen, count := map[string]*Picture{}, 0
	return func(address string) *Picture {
		if find == nil || count >= maxPictures {
			return nil
		}
		pic, ok := seen[address]
		if !ok {
			if pic = find(address); pic != nil && (pic.Width < 1 || pic.Height < 1) {
				pic = nil
			}
			seen[address] = pic
		}
		if pic != nil {
			count++
		}
		return pic
	}
}

const emuPixel = 9525 // 96 dpi

// fit görseli oranını bozmadan alana sığdırır; küçük görsel büyütülmez.
func (p *Picture) fit(wide, high int) (w, h int) {
	w, h = p.Width*emuPixel, p.Height*emuPixel
	if w > wide {
		w, h = wide, h*wide/w
	}
	if h > high {
		w, h = w*high/h, high
	}
	return max(w, 1), max(h, 1)
}

// media görselleri pakete birer kez koyar.
type media struct {
	dir   string
	names map[*Picture]string
	parts []part
}

func (m *media) name(p *Picture) string {
	if m.names == nil {
		m.names = map[*Picture]string{}
	}
	if m.names[p] == "" {
		m.names[p] = fmt.Sprintf("image%d.%s", len(m.names)+1, p.Kind)
		m.parts = append(m.parts, part{m.dir + "media/" + m.names[p], "", string(p.Data)})
	}
	return m.names[p]
}

# ADR-0042: Word, PDF ve sunum çıktısı

**Durum:** Kabul edildi (2026-12-27)

## Bağlam
Çalışma panelindeki metin ve sohbetler Markdown'dur. Kullanıcı bunları Word'de düzenlemek, PDF olarak vermek ya da sunuma çevirmek ister. Ek program kurulmasın.

## Karar
- Markdown tek yerde, sunucuda ayrıştırılır (`goldmark`). Ara yapı başlık, paragraf, madde, tablo, kod ve alıntıdır.
- **Word ve sunum** dosyalarını servis kendisi yazar. Gerçek başlık biçemleri, numaralı listeler ve tekrar eden tablo başlığı kullanılır; belge Word'de düzenlenebilir kalır.
- **Sunum:** İlk başlık açılış slaydıdır, sonraki her birinci ve ikinci düzey başlık yeni slayt açar. Sığmayan içerik aynı başlıkla sonraki slayta geçer. Tablo ve kod kendi slaydını alır.
- **PDF:** Kurulu Chrome ya da Edge penceresiz açılıp sayfayı yazdırır (ADR-0041'deki tarayıcı bulma). Profil her seferinde boştur ve silinir. Sayfa betik çalıştırmaz, dışarıdan bir şey yüklemez.
- Metindeki ham HTML çalışmaz, yazı olarak görünür. Bağlantıların yalnızca `http`, `https` ve `mailto` olanları kalır.

## Sonuçlar
- Chrome ya da Edge olmayan bilgisayarda PDF hazırlanamaz; hata bunu ve Word seçeneğini söyler.
- Slayta sığma, karakter sayısından tahmin edilir. Sunumda resim, konuşmacı notu ve tasarım seçimi yoktur.
- Matematik yazımı (LaTeX) biçimlenmez, yazıldığı gibi kalır.

## Değerlendirilen diğer seçenekler
- **Pandoc ya da LibreOffice:** İkisi de büyük bir program kurdurur.
- **Go ile PDF yazmak:** Tablo, satır kırma ve emoji için ayrı bir dizgi motoru ve yazı tipi taşımak gerekirdi.
- **Word'ü yönetmek:** Her bilgisayarda Office yok; ayrıca servis kullanıcının açık belgelerine karışabilirdi.

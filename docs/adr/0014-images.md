# ADR-0014: Görsellerin saklanması ve yönlendirme

- **Durum:** Kabul edildi · **Tarih:** 2026-12-25

**Bağlam:** Telefon fotoğrafı birkaç megabayttır, 8 bin parçalık bağlama da sığmaz.
**Karar:**
- Görsel tarayıcıda en çok 1,6 megapiksele küçültülüp JPEG yapılır. Bu, konum gibi gömülü bilgileri de siler. Servis yalnızca JPEG ve PNG, en çok 5 MB ve kenarı 4096 pikselden kısa dosya kabul eder.
- Görseller veritabanında durur. Planda büyük dosyalar diskteydi; küçültülmüş görsel birkaç yüz kilobayttır ve böylece yedek tek dosya kalır. Belgeler (2.0) için bu karar yeniden değerlendirilir.
- Bağlam hesabında görsel, genişlik × yükseklik / 784 parça sayılır.
- Sohbette görsel varsa ve seçili model görsel okuyamıyorsa, kurulu ilk görsel okuyan model cevaplar; cevabın altında modelin adı yazar. Yetenek Ollama'nın model listesindeki `vision` bilgisinden okunur.
- Mesaja eklenmeyen görsel bir gün sonraki açılışta silinir. Sohbet kalıcı silinince görselleri de silinir.
**Elenen:** Özgün dosyayı saklamak, görseli seçili modele sessizce göndermemek.
**Sonuç:** Çok ince yazılı büyük ekran görüntüleri küçülünce okunmayabilir; kullanıcı ilgili bölümü kırpmalıdır.

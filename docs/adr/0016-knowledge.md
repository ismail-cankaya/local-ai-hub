# ADR-0016: Bilgi havuzu araması

- **Durum:** Kabul edildi · **Tarih:** 2026-12-25

**Bağlam:** Gömme modeli kurulu değil ve kullanıcı istemeden indirilmez. Türkçede kelimeler ek alır.
**Karar:**
- Her havuzun en çok bir klasörü olur; klasör dakikada bir okunur, hiçbir zaman değiştirilmez. Yüklenen dosyalar da eklenebilir. Klasöre ulaşılamazsa (çıkarılmış disk) eldeki dizin korunur.
- Klasör yolu yalnızca bilgisayarın kendisinden verilir; telefon rastgele klasör okutamaz. Bilinen belge ve metin türleri okunur; nokta ile başlayan klasörler, bağlantılar ve 5000'den sonraki dosyalar atlanır.
- Kelime araması SQLite FTS5'tir: kelimelerin ilk beş harfi aranır, sık geçen soru kelimeleri atılır.
- Gömme modeli kuruluysa anlam araması da yapılır; vektörler veritabanında durur, benzerlik Go'da hesaplanır. İki sıralama, sıra numaralarına göre (RRF) birleştirilir, sorunun daha çok kelimesini taşıyan parça öne alınır. Gömme modeli yoksa kelime araması tek başına çalışır.
- Cevaba verilen parçalar numaralanıp mesajla saklanır; [1] gibi numaralar kaynağı açar. Parça bulunamazsa model hiç çalıştırılmaz, "bulamadım" yazılır.
**Elenen:** sqlite-vec (Go'da C'siz sürümle birlikte çalışmıyor), dosya sistemi bildirimleri (ağ ve bulut klasörlerinde güvenilmez), ayrı yeniden sıralama modeli (Ollama'da yok).
**Sonuç:** 100 bin parçanın üstünde anlam araması yavaşlar. Modelin her iddiaya numara koyması istemle istenir, garanti edilemez.

**Güncelleme (2027-01-01):** Benzerlik eşiği bge-m3 ile 15 Türkçe soruda ölçülüp 0,42 yapıldı; gömme modelinin açılması 1 dakika beklenir.

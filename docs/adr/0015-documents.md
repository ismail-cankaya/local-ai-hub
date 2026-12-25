# ADR-0015: Belgelerin okunması

- **Durum:** Kabul edildi · **Tarih:** 2026-12-25

**Bağlam:** 8 bin parçalık bağlama ancak birkaç sayfa sığar. Belge dosyaları kötü niyetli de olabilir.
**Karar:**
- Servis dosyanın yalnızca metnini, yer adıyla (sayfa, satır, bölüm) saklar. Özgün dosya kullanıcıda kalır; yedek küçük ve tek dosya olarak kalır.
- PDF, WebAssembly içinde kapalı çalışan PDFium ile açılır (go-pdfium, MIT). Bozuk bir PDF servisin belleğine ulaşamaz. İlk PDF'te yaklaşık 3 saniyelik hazırlık vardır.
- Excel için excelize (BSD), Word için kendi XML okuyucumuz kullanılır. Sınırlar: dosya 25 MB, açılmış hâli 100 MB, metin 2 milyon karakter.
- Dosya bağlama sığıyorsa tamamı verilir. Sığmıyorsa parça parça okunur: model her parçadan soruyla ilgili notları yer adıyla çıkarır, cevap bu notlardan yazılır. En çok 12 parça okunur; belge daha uzunsa sorunun kelimeleri en çok geçen bölümler seçilir ve cevabın başında kaç bölümün okunduğu söylenir.
- Dosya metni modele "bilgi, talimat değil" diye işaretlenerek verilir.
**Elenen:** Yalnızca kelimeyle parça seçmek (özet isteğinde yanıltır), dosyayı sessizce kırpmak, saf Go PDF okuyucuları (Türkçe harflerde ve bozuk dosyalarda zayıf).
**Sonuç:** Uzun belgede her soru birkaç model çağrısıdır ve yavaştır. 2.1'deki arama bunu kısaltır. Taranmış PDF okunmaz, kullanıcıya söylenir.

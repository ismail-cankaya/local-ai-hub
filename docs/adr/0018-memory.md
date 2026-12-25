# ADR-0018: Hafıza

- **Durum:** Kabul edildi · **Tarih:** 2026-12-25

**Karar:**
- Hafıza kısa cümlelerden oluşur ve sistem istemine eklenir; en çok 1500 karakter, en yeniler önce.
- "Bunu hatırla: …" ile başlayan mesaj kuralla tanınır ve hemen kaydedilir; ne kaydedildiği cevabın başında yazar. Modelin yorumuna bırakılmaz.
- Öneri, cevap bittikten sonra modele sorulur ve ancak mesajda birinci tekil bir anlatım varsa. Öneri onaylanana kadar hiçbir isteme girmez.
- Hafızasız sohbette hafıza okunmaz, yazılmaz, öneri çıkmaz. Proje sohbetinden de öneri çıkmaz; projenin bilgisi genel hafızaya sızmasın.
**Elenen:** Kendiliğinden kaydetmek, bütün geçmişi vektörle aramak.
**Sonuç:** Silinen bilgi, daha önce geçtiği sohbetin kendi mesajlarında durur; o sohbette model yine görebilir.

# ADR-0022: Google hizmeti olmadan bildirim

- **Durum:** Kabul edildi · **Tarih:** 2026-12-25

**Bağlam:** Google'ın bildirim hizmeti, sohbet başlıklarını bilgisayarın dışındaki bir sunucudan geçirir ve hesap ister. Sürekli açık bağlantı ise pil harcar.
**Karar:**
- Servis 20 saniyeden uzun süren ve durdurulmamış cevaplar için bir bildirim kaydı tutar (son 200). Bildirimden sorulan sorunun cevabı kısa sürse de haber verilir. Kayıt sohbetle birlikte silinir.
- `GET /notifications?after=&wait=` iş sürüyorsa ve yeni kayıt yoksa en çok 50 saniye bekler ve süren iş olup olmadığını da söyler.
- Telefon yalnızca süren iş varken bir ön plan hizmetiyle bekler; iş bitince hizmet kapanır. İş yokken 15 dakikada bir tek istek yapılır, bu kapatılabilir.
- Uygulama ekrandayken bildirim gösterilmez. Kilit ekranında yalnızca "Cevap hazır" yazar, içerik görünmez.
- Cihazın eşleşmesi kaldırılmışsa arka plan denetimi de telefondaki kasayı siler.
**Elenen:** Firebase; sürekli açık bağlantı.
**Sonuç:** Bilgisayardan başlatılan bir işin bildirimi telefona 15 dakikaya kadar, telefon uzun süre hareketsizse Android'in izin verdiği aralığa kadar gecikebilir.

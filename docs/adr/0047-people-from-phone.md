# ADR-0047: Kişileri sahibin telefonundan yönetme

- **Durum:** Kabul edildi · **Tarih:** 2027-01-01 · ADR-0035'i genişletir

**Bağlam:** Kişi eklemek, süresini uzatmak ya da erişimini kapatmak için bilgisayarın başına geçmek gerekiyordu. Oysa erişimi acele kapatma ihtiyacı çoğunlukla evden uzakta doğar.
**Karar:** Kişileri listeleme, ekleme, değiştirme ve erişimi kapatma uçları "yalnızca bilgisayar" düzeyinden "sahip" düzeyine indi. Cihaz eşleme ve kişiyi verisiyle birlikte silme bilgisayarda kaldı.
**Alternatifler:** Hepsini telefona açmak (çalınan telefon yeni cihaz ekleyebilir ve veriyi geri dönüşsüz silebilirdi), yalnızca kapatmayı açmak (süre uzatmak için yine bilgisayara gidilirdi).
**Sonuçlar:** Sahibin telefonunu ele geçiren kişi başkalarının erişimini kapatabilir ya da süresini uzatabilir; ama yeni cihaz eşleyemez, veri silemez ve başkasının sohbetini göremez. Kaybolan telefon Cihazlar sayfasından kapatılır.

# ADR-0035: Kullanıcılar, misafirler ve paylaşım

- **Durum:** Kabul edildi · **Tarih:** 2026-12-25

**Bağlam:** Aileden biri ya da bir misafir sistemi kullanabilmeli; kimse ötekinin verisini API'den de görememeli.
**Karar:**
- Parola yoktur. Kişi, eşleşmiş cihazıyla tanınır (ADR-0010). Eşleştirme kodu bir kişi için üretilir; bilgisayarın kendi ekranı her zaman sahibindir.
- Üç rol vardır: sahip, üye, misafir. Misafir yalnızca sohbet eder; web, araç, görev ve kalıcı bilgi alanları kapalıdır ve erişimi verilen günde biter.
- Her API ucu bir düzeyle kayıt edilir (herkes, misafir, üye, sahip, yalnızca bilgisayar). Düzeysiz uç yazılamaz.
- Model izni, günlük sınır ve süre tek yerde, üretim başlarken denetlenir; arka plan görevleri de aynı denetimden geçer. Sınır, yerel güne göre başlatılan cevap ve görsel sayısıdır.
- Paylaşılan sohbet, paylaşıldığı andaki yazışmanın salt okunur hâlidir. Tahmin edilemeyen adresle, süreli ve geri alınabilir biçimde açılır. Ekler, araç sonuçları ve sonraki mesajlar görünmez. Adres yalnızca Tailscale ağında açılır; dışarıya yayın yoktur.
- Kişiyi kaldırmak iki adımdır: erişimi kapatmak ve ayrıca verisini silmek.

**Alternatifler:** Parola ve oturum açma (evde bir yük daha, sızacak bir şey daha), herkese ayrı servis (tek ekran kartı sırası bozulur).
**Sonuçlar:** Bilgisayarı kullanan herkes sahibin oturumundadır; ikinci kişi kendi cihazından girer. Bilgisayarın sahibi veritabanı dosyasına ulaşabildiği için ayrım, kullanıcıları birbirinden korur, makinenin sahibinden değil.

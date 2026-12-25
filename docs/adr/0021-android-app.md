# ADR-0021: Android uygulaması

- **Durum:** Kabul edildi · **Tarih:** 2026-12-25

**Bağlam:** Plan, evde servise doğrudan ev ağından bağlanmayı ve sertifika sabitlemeyi öngörüyordu. Kesin kural servisin yalnızca 127.0.0.1'i dinlemesidir.
**Karar:**
- Uygulama her yerde aynı Tailscale adresini kullanır. İki cihaz aynı ağdayken Tailscale trafiği zaten doğrudan taşır; ikinci bir kapı açmaya gerek kalmaz. Adres geçerli HTTPS sertifikası taşıdığından sabitleme de gerekmez, `https` dışındaki adres kabul edilmez.
- Eşleşme web ile aynı uçtan yapılır. Cihaz anahtarı Android Keystore ile şifrelenmiş kasada durur.
- Flutter ve Riverpod. Telefona özgü işler (kasa, dosya, kamera, bildirim, paylaşma) eklenti yerine tek bir Kotlin katmanındadır; arka plan hizmeti de aynı kasayı okur.
- Metinler web'in dil dosyasının kopyasından gelir; test kopyanın aynı kaldığını denetler.
- Uygulama sohbet içindir. Model, havuz, proje kurma ve ayar sayfaları web'de kalır.
**Elenen:** Web arayüzünü uygulama içinde göstermek (çevrimdışı okuma ve sıraya alma zayıf kalır); remote-control paketlerini kopyalamak (ev ağı bağlantısı için yazılmışlar).
**Sonuç:** Telefonda Tailscale açık olmalıdır.

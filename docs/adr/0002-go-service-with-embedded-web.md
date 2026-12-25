# ADR-0002: Web arayüzünü içinde taşıyan Go servisi

- **Durum:** Kabul edildi · **Tarih:** 2026-12-25

**Bağlam:** Kurulum tek dosya olmalı, arka planda az bellek kullanmalı.
**Karar:** Tek Go programı API'yi ve derlenmiş React arayüzünü (`go:embed`) sunar. Ayrı masaüstü uygulaması yapılmaz. HTTP için standart kütüphane kullanılır.
**Elenen:** Laravel ve Python (çalışma ortamı kurdurur), Flutter web (metin ağırlıklı arayüzde zayıf).
**Sonuç:** Web değişince servis yeniden derlenir. Geliştirirken Vite sunucusu API'ye vekillik eder.

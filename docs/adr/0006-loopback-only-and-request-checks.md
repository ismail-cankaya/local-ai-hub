# ADR-0006: Yalnızca yerel adres ve istek denetimi

- **Durum:** Kabul edildi · **Tarih:** 2026-12-25

**Bağlam:** 1.2'ye kadar giriş yok. Ziyaret edilen bir site, tarayıcı üzerinden yerel servise istek atabilir (CSRF, DNS rebinding).
**Karar:** Servis yerel olmayan adreste açılmayı reddeder. `Host` yalnızca `127.0.0.1` ya da `localhost` olabilir, `Origin` varsa aynı adres olmalıdır, gövdeli istekler `application/json` olmalıdır. Sıkı bir içerik güvenliği kuralı (CSP) gönderilir; uzaktaki görseller yüklenmez.
**Sonuç:** Uzaktan erişim 1.2'de eşleşmeyle birlikte ayrıca tasarlanır.

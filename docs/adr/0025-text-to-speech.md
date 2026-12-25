# ADR-0025: Sesli okuma

- **Durum:** Kabul edildi · **Tarih:** 2026-12-25

**Bağlam:** Cevap bitmeden okunmaya başlamalı; sayı, tarih ve biçim işaretleri düzgün okunmalı.
**Karar:**
- Sesi sherpa-onnx 1.13.8 üretir, Piper'ın üç Türkçe sesiyle ve işlemcide. 2.0'dan sonrası Türkçe telaffuzu içermediği için sürüm yükseltilmez.
- Cümleleri servis böler ve okunacak hâle getirir: kod atlanır; tarih, saat, para, yüzde ve kısaltmalar açılır. Web ve telefon yalnızca "n. cümle"yi ister, böylece aynı kural iki yerde yazılmaz.
- Cevap sürerken istek, cümle tamamlanana kadar bekler. Biri çalınırken sonraki hazırlanır.
- Program argümanlarını Windows'un eski kod sayfasıyla okur; servis metni bu çevrimden UTF-8 olarak çıkacak biçimde verir.
**Elenen:** Piper'ın kendi programı (2023 sürümünün özeti yayımlanmamış, yenisi Python ister); tarayıcının sesi (cihazdan cihaza değişir, bazı tarayıcılarda metni dışarı gönderir).
**Sonuç:** Program her cümlede modeli yeniden açar. Gecikme rahatsız ederse açık kalan bir program gerekir. DFKI sesinin kaynağı ticari kullanıma kapalıdır.

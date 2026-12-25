# ADR-0027: Görsel üretme

- **Durum:** Kabul edildi · **Tarih:** 2026-12-25

**Bağlam:** 8 GB ekran kartı sohbet modeliyle görsel modelini birlikte taşımaz.
**Karar:**
- Görseli stable-diffusion.cpp üretir (master-1307, Vulkan paketi). Program her görselde açılıp kapanır, bellek kendiliğinden boşalır.
- İş, sohbetle aynı ekran kartı sırasına girer. Sıra gelince Ollama'nın bellekteki modelleri boşaltılır; sonraki soru modeli yeniden yükler. Bu, Open WebUI'nin yüklediği modeli de kapsar.
- İki model önerilir: FLUX.2 klein 4B (5,3 GB, düzenleme de yapar) ve Z-Image-Turbo (6,7 GB). İkisi de Apache 2.0.
- Görseller öteki veriler gibi veritabanında durur, yedeğe girer. Tarif, biçim, model ve tohum saklanır. İndirilen dosyaya tarif gömülmez.
- Galeri küçük JPEG gösterir, özgün PNG açılınca gelir.
**Elenen:** Hazır sunucusu (modeli kartta tutar, girişi yoktur); CUDA paketi (1 GB, Vulkan 33 MB; hız yetmezse eklenir); ComfyUI (Python ister).
**Sonuç:** Her görselde model diskten yeniden okunur. Metin okuyucu iki modelde ayrı ayrı iner (2,5 GB fazladan). Telefon uygulamasında galeri yok, sayfa telefonun tarayıcısında açılır.

## Ek: düzenleme (4.4)
- Tarifle düzenlemeyi FLUX.2 klein yapar; görsel referans olarak verilir. Z-Image düzenlemez.
- Alan seçilince model yine bütün görseli üretir. Servis yalnızca seçilen yeri alır, geri kalan özgün piksellerdir. Kenardaki yumuşama seçimin içinde kalır. Modelin kendi maske desteğine güvenilmez.
- Düzenleme yeni bir görseldir; özgünü, onu kullanan bir düzenleme durdukça silinmez.
- Büyütmede Real-ESRGAN (BSD-3) dört kat üretir, sonuç iki kata indirilir: daha temiz ve dosya küçük.

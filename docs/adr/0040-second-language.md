# ADR-0040: İkinci arayüz dili

- **Durum:** Kabul edildi · **Tarih:** 2026-12-25

**Bağlam:** Arayüz metinleri baştan beri tek dosyada tutuldu. İkinci dil İngilizce.
**Karar:**
- Dil dosyaları `web/src/locales/{tr,en}.json`; telefon aynı dosyaların kopyasını ve kendi `*_mobile.json` dosyalarını kullanır. Test, iki dilde anahtarların ve yer tutucuların aynı olmasını şart koşar.
- Web'de dil Ayarlar'dan seçilir ve o tarayıcıda saklanır; seçilmezse Türkçedir. Telefonda uygulama telefonun dilini izler: İngilizceyse İngilizce, değilse Türkçe.
- Servisin modele yazdığı yönergeler, araç tanımları, Türkçe sınama ve dikte cümleleri Türkçe kalır. Cevabın dili sorudan gelir.

**Elenen:** Çeviri kitaplığı (iki dil için gereksiz), dili hesapta saklamak (paylaşılan sayfa ve eşleşme ekranı hesaptan önce açılır).
**Sonuç:** Yeni metin iki dosyaya birden yazılır; biri eksikse test geçmez.

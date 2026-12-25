# ADR-0024: Yardımcı programlar ve sesle yazma

- **Durum:** Kabul edildi · **Tarih:** 2026-12-25

**Bağlam:** Ollama ses yazmaz, seslendirmez, görsel üretmez. Bunlar ayrı programlar ve büyük modeller ister.
**Karar:**
- Program ve modeller servisle gelmez; kullanıcı kendi sayfasından kurar. Adresleri ve SHA-256 özetleri kodda sabittir, özeti tutmayan kurulmaz. Yarıda kalan indirme sürer. Veri klasöründe `helpers/` altında dururlar, yedeğe girmezler.
- Program ilk istekte açılır, 5 dakika boşta kalınca kapanır. Servis nasıl kapanırsa kapansın Windows iş nesnesi onu da kapatır.
- Program giriş istemez; bu yüzden yalnızca 127.0.0.1'de, her açılışta rastgele kapı ve yolda dinler. Ziyaret edilen bir site onu bulamaz.
- Yazıya dökmeyi whisper.cpp işlemcide yapar; ekran kartı ve sırası sohbete kalır. Üç model kurulabilir, seçim kullanıcının kendi kayıtlarındaki yanlış sözcük oranına göre yapılır.
- Sesi tarayıcı ve telefon 16 kHz WAV'a çevirir; ses ham gövdeyle gider. `audio/wav` türü başka siteden izinsiz gönderilemediği için istek denetimi zayıflamaz.
- Yazıya dökülen metin soruya eklenir, kendiliğinden gönderilmez. Ses dosyasının metni belge olarak eklenir.
**Elenen:** sherpa-onnx'i Go'ya bağlamak (C derleyicisi ister); ffmpeg (tarayıcı ve Android sesi zaten çözer); kartta çalışan sürüm (700 MB ve sohbet modeliyle bellek kavgası).
**Sonuç:** Model karşılaştırması gerçek kayıt ister; onu kullanıcı yapar. Tarayıcıda mikrofon yalnızca HTTPS'te ya da bilgisayarın kendisinde açılır.

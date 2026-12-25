# ADR-0026: Sesli sohbet

- **Durum:** Kabul edildi · **Tarih:** 2026-12-25

**Bağlam:** Dinle, düşün, konuş döngüsü el değmeden sürmeli; kullanıcı araya girebilmeli; telefon cepteyken de çalışmalı.
**Karar:**
- Konuşmanın başını ve sonunu istemci bulur: ses düzeyi, ortamın son üç saniyedeki en sessiz ânıyla karşılaştırılır. Yalnızca konuşma içeren parça bilgisayara gider.
- Söze girilince okuma durur. Yazıya dökülen bir şey varsa süren cevap iptal edilir ve yeni soru sorulur; yoksa okuma kaldığı yerden sürer.
- Asistan konuşurken eşik yükselir, yankı ayıklama açıktır.
- Sesli soruda modele kısa ve biçimsiz cevap vermesi söylenir. Whisper'ın sessizlikte uydurduğu bilinen cümleler atılır.
- Telefonda mikrofon türünde bir ön plan hizmeti çalışır; bildirimden bitirilebilir. Sesli soru çevrimdışı sıraya girmez.
**Elenen:** Silero gibi bir ses algılama modeli (tarayıcıya ONNX, telefona ayrı kitaplık ister); sürekli ses akışını bilgisayara yollamak (pil ve veri tüketir).
**Sonuç:** Kurallar web'de ve telefonda iki kez yazılıdır, testleri aynı durumları sınar. Gürültülü yerde yanlış algılama olursa bir algılama modeli gerekir.

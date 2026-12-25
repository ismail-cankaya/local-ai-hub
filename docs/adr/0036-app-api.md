# ADR-0036: Uygulamalara açık API

- **Durum:** Kabul edildi · **Tarih:** 2026-12-25

**Bağlam:** Kullanıcının başka projeleri yerel modeli, yalnızca adres ve anahtar değiştirerek kullanabilmeli. Bilgi havuzları da başka araçlara açılabilmeli.
**Karar:**
- `/v1` altında OpenAI'ın `chat/completions`, `embeddings` ve `models` uçları, `/mcp` adresinde durumsuz bir MCP sunucusu vardır. İkisi de yalnızca uygulama anahtarıyla çalışır; çerez ve "bu bilgisayardan geldi" bilgisi yetmez.
- Anahtarı yalnızca bilgisayarın ekranı üretir. Bir kez gösterilir, özeti saklanır. Her anahtarın model listesi, günlük sınırı ve açılan havuzları vardır; havuz seçilmediyse MCP boştur.
- İstek, Ollama'nın kendi OpenAI ucuna iletilmez; motor arayüzünden geçer. Böylece ekran kartı sırası, bağlam boyutu ve model izinleri sohbetlerle ortak kalır, motor değişirse uygulamalar etkilenmez.
- Yerine getirilemeyen istek (birden çok cevap, zorunlu araç, internet adresli görsel) sessizce yok sayılmaz, hata döner. Bağlama sığmayan istek kırpılmaz, reddedilir.
- Kullanım kaydı zaman, model, jeton ve süreyi tutar; istek ve cevap metni saklanmaz. Kayıt 30 gün durur.
- Tarayıcıdan başka sitelerin çağırmasına izin verilmez (CORS yok): anahtar web sayfasına konmamalıdır.

**Sonuçlar:** Servis 127.0.0.1'i dinlemeyi sürdürür. Aynı bilgisayardaki Docker kapsayıcıları `host.docker.internal` ile, uzak projeler açık uzaktan erişimle ulaşır.

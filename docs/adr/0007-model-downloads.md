# ADR-0007: Model indirme

- **Durum:** Kabul edildi · **Tarih:** 2026-12-25

**Bağlam:** İndirme gigabaytlarca sürer, yarıda kesilebilir; yabancı kaynaktan gelen model risklidir.
**Karar:** İndirmeyi yalnızca kullanıcı başlatır. Yalnızca Ollama'nın resmî kitaplığındaki adlar kabul edilir (`ad` ya da `ad:etiket`); adres, kullanıcı adı ve bulut modelleri reddedilir. İndirme tarayıcıdan bağımsız sürer, aynı anda tek indirme olur. Durum bellekte tutulur, yarım dosyayı Ollama saklar ve aynı ad yeniden istenince kaldığı yerden sürer. Toplam boyut belli olunca boş alan denetlenir ve 2 GB pay bırakılır.
**Elenen:** Hugging Face adresleri (ileride ayrı karar), durumu veritabanında tutmak (Ollama zaten sürdürüyor).
**Sonuç:** Servis yeniden başlarsa indirme durur; kullanıcı yeniden başlatır, inen kısım kaybolmaz.

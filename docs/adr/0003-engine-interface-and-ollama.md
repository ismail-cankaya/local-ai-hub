# ADR-0003: Motor arayüzü ve Ollama

- **Durum:** Kabul edildi · **Tarih:** 2026-12-25

**Bağlam:** Modeller ve motorlar hızlı değişiyor.
**Karar:** Servis motora `engine.Engine` arayüzünden ulaşır; ilk uygulama Ollama'dır. En düşük sürüm 0.35.0'dır. Bulutta çalışan modeller listelenmez. `num_ctx` her istekte servisten gider (başlangıç 8192), çünkü Ollama küçük kartlarda varsayılanı 4096'da tutup geçmişi sessizce kırpıyor.
**Sonuç:** Servis uzun geçmişi kendisi kırpar ve en yeni mesajları korur. Parça sayısı karakterden tahmin edilir, kesin değildir.

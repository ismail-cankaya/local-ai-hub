# ADR-0001: Tek depo ve belge düzeni

- **Durum:** Kabul edildi · **Tarih:** 2026-12-25

**Bağlam:** Servis, web ve sonra Android aynı API sözleşmesini paylaşıyor.
**Karar:** Hepsi bu depoda durur; belge düzeni remote-control ile aynıdır. Sözleşme `protocol/openapi.yaml` dosyasıdır.
**Elenen:** Parça başına depo. Tek değişiklik için birden çok depoda sürüm eşlemek gerekirdi.
**Sonuç:** Bir özellik tek commit'te servis, web ve belgeyle birlikte değişebilir.

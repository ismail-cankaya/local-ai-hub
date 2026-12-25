# ADR-0011: Canlı eşitleme

- **Durum:** Kabul edildi · **Tarih:** 2026-12-25

**Bağlam:** Bilgisayarda başlayan sohbet telefonda da anında görünmeli; sonra çevrimdışı eşitleme (3.3) aynı temeli kullanacak.
**Karar:** Sohbeti değiştiren her işlem aynı veritabanı işleminde `changes` tablosuna artan sıra numaralı bir satır yazar. `GET /events?after=` önce kaçırılanları, sonra yenileri SSE ile verir. Olay yalnızca neyin değiştiğini söyler, içeriği istemci mevcut uçlardan okur. Aynı sohbetin eski satırı yeni satır yazılırken silinir; tablo sohbet sayısı kadar kalır.
**Elenen:** İçeriği olayla göndermek (iki ayrı doğruluk kaynağı olurdu), düzenli sorgulama.
**Sonuç:** Akan cevabın parçaları bu kanaldan geçmez; onlar ADR-0005'teki akıştan gelir.

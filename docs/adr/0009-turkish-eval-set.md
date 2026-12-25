# ADR-0009: Türkçe sınama seti

- **Durum:** Kabul edildi · **Tarih:** 2026-12-25

**Bağlam:** Model seçimi genel sıralamalara değil, kendi işine göre yapılmalı.
**Karar:** `server/internal/evals/turkish.json` içinde kısa sorular durur. Puanı kural verir: cevap beklenen desene uymalı, yasak desene uymamalı. Sorular model model sorulur, böylece kart her soruda model değiştirmez. Sınama sıcaklık 0 ile yapılır. Kullanıcının kendi sorusuyla yan yana deneme aynı yolu kullanır ama puanlanmaz.
**Elenen:** Bir modele puanlatmak: hakem de aynı küçük modellerden biri olurdu.
**Sonuç:** Kurallar doğruluğu ölçer, üslubu ölçmez. 12 soruluk set küçük farkları ayıramaz; 1-2 soruluk fark sıralama sayılmaz.

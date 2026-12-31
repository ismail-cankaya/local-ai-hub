# ADR-0028: Araç çağırma ve izinler

- **Durum:** Kabul edildi · **Tarih:** 2026-12-25

**Bağlam:** Model araç çağırınca servis onun adına iş yapar. Modelin okuduğu sayfa ya da belge onu kandırabilir.
**Karar:**
- İzni model değil servis verir. Kural tek yerdedir (`runs/permissions.go`):

| Düzey | Kural |
|---|---|
| `read` | Sorulmaz |
| `network` | Sorulur; "bu sohbette hep" denebilir |
| `write`, `execute` | Her seferinde sorulur |
| `danger` | Her seferinde sorulur |

- Sohbete kullanıcının dosyalarından içerik girdiyse `network` izni hatırlanmaz, her çağrıda yeniden sorulur. Böylece bir belgedeki gizli talimat, içeriği arama sorgusuyla sessizce dışarı taşıyamaz.
- Düzeyi bilinmeyen araç `danger` sayılır.
- Onay beklerken ekran kartı sırası bırakılır; öteki sohbetler sürer.
- Her çağrı girdisi, kararı ve sonucuyla saklanır. Kayıt sohbetle birlikte kalıcı silinir.
- Araçlar mesaj başına açılır ve kapalı başlar. Motorun "tools" yeteneğini bildirmediği modelde açılamaz; sınanmamış ya da 100 üzerinden 80'in altında kalan modelde uyarı çıkar.
- Bir cevapta en çok 8 adım vardır. Aynı çağrı aynı girdiyle ikinci kez çalıştırılmaz.
**Elenen:** Modelden "tehlikeli mi" diye sormak; bütün araçlara toptan izin; onay için süre sınırı (servis beklemekten zarar görmez, kullanıcı telefondan dönebilir).
**Sonuç:** Araç çıktıları sonraki sorularda bağlama girmez; model yalnızca kendi yazdığı cevabı görür. Uzun işler 5.3'teki görevlerle yapılır.

**Güncelleme (2027-01-01):** Araçtan gelen belge metni `| ` ile işaretlenir ve ardından kullanıcının isteği yinelenir. Bu yalnızca zorlaştırır; asıl koruma izin kuralıdır. Araçsız yolda işaretleme gerçek modelle daha kötü sonuç verdiği için uygulanmadı.

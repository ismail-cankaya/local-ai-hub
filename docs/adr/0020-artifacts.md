# ADR-0020: Çalışma paneli ve kapalı önizleme

- **Durum:** Kabul edildi · **Tarih:** 2026-12-25

**Bağlam:** Küçük modeller uzun metni baştan yazarken geri kalanını bozar. Modelin yazdığı sayfa güvenilmezdir.
**Karar:**
- Çalışma bir cevaptan ya da kod bloğundan açılır. Her değişiklik yeni sürümdür; geri dönmek de eski metinle yeni sürüm açar, hiçbir sürüm silinmez.
- Modele yalnızca seçili bölüm ve yakın çevresi verilir, o da yalnızca bölümün yenisini yazar. Yerine koyma işini servis yapar; seçimin dışı bu yüzden değişemez.
- Düzenleme servisin içinde yürür, istemci kopsa da biter. Yarıda kalan ya da kesilen düzenleme sürüm olmaz.
- Önizleme ayrı bir uçtan, `sandbox` güvenlik başlığıyla gelir: kendi kökeni yoktur, ağa, çereze ve servise erişemez. Uç yalnızca çerçeve içinde açılır. Çerçevenin başka siteye gitmesini ana sayfanın içerik kuralı engeller.
- Diyagram için Mermaid programın içinde gelir, internetten yüklenmez.
**Elenen:** Bütün belgeyi modele yeniden yazdırmak; önizlemeyi ana sayfanın içinde (`srcdoc`) çalıştırmak.
**Sonuç:** Dışarıdan kütüphane yükleyen sayfalar önizlemede eksik görünür. Program yaklaşık 3 MB büyür.

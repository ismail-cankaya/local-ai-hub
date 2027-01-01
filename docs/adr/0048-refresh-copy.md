# ADR-0048: Kod çalışmasında kopyayı yenileme

- **Durum:** Kabul edildi · **Tarih:** 2027-01-01 · ADR-0034'ü tamamlar

**Bağlam:** Kopya yalnızca çalışma açılırken alınıyordu. Kullanıcı asıl klasörde çalışmaya devam edince model eski kodu görüyor, önerisi de yazılırken çatışıyordu.
**Karar:** Yenileme dosya düzeyinde üç yanlı karşılaştırmadır: asıl klasör, ilk kopya (`base`) ve modelin kopyası (`work`). Modelin dokunmadığı dosya iki kopyada da yenilenir. İki tarafın da değiştirdiği dosyaya dokunulmaz ve adı gösterilir. Yenileme kendiliğinden yapılmaz; kullanıcı düğmeye basar.
**Alternatifler:** Aynı dosyadaki satırları kendiliğinden birleştirmek (test edilmemiş, kimsenin yazmadığı bir kod ortaya çıkarır), her soruda kendiliğinden yenilemek (model çalışırken altındaki dosya değişir).
**Sonuçlar:** Hiçbir yenileme modelin değişikliğini silmez ve asıl klasöre yazmaz. Çakışan dosyada kullanıcı ya öneriden vazgeçip klasördekini alır ya da değişikliği elle taşır.

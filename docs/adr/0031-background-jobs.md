# ADR-0031: Arka plan görevleri

- **Durum:** Kabul edildi · **Tarih:** 2026-12-25

**Bağlam:** Çok adımlı bir iş dakikalar sürer, servis bu arada yeniden başlayabilir. Küçük model uzun bir işi tek seferde toparlayamaz.
**Karar:**
- Görevin kendi sohbeti vardır. Model önce planı JSON olarak yazar; plan kullanıcı onaylayınca başlar (istenirse sormadan).
- Her adım o sohbette araçları açık, ayrı bir sorudur. İzin, kaynak ve kayıt kuralları sohbettekinin aynısıdır; görev ayrıcalık kazanmaz.
- Plan ve adım durumu her değişiklikte kaydedilir. Yeniden açılışta biten adımlar yinelenmez, yarım kalan adım baştan yapılır.
- Süre ve araç çağrısı sınırı adımlar arasında denetlenir. Sınıra gelince görev durur ve sorar: sürdür, elindekiyle bitir ya da vazgeç. Onay beklenen süre sayılmaz.
- Rapor yalnızca adım sonuçlarından yazılır; kaynaklar yeniden numaralanır. Sonra kaynak gösteren cümleler, kaynak metniyle birlikte modele denetletilir ve bulunamayanlar gösterilir.
- Onay 15 saniye beklerse telefona haber gider.
**Elenen:** Tek uzun araç döngüsü (bağlama sığmaz, kaldığı yerden süremez); hazır iş kuyruğu kitaplığı.
**Sonuç:** Yarım kalan adımın araçları ikinci kez çalışabilir; değiştiren araçlar zaten her seferinde sorar. Sınır adımın ortasında kesmez, bir adım kadar aşılabilir. Denetimi de aynı model yapar: uyarıdır, güvence değildir.

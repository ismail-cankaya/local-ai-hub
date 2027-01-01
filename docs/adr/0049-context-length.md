# ADR-0049: Bağlam uzunluğu modele göre

- **Durum:** Kabul edildi · **Tarih:** 2027-01-01

**Bağlam:** Bütün modeller 8192 jetonla çalışıyordu. Uzun belge parça parça okunuyor, uzun sohbetin başı düşüyordu. Küçük bir model ekran kartında çok daha uzun bağlama yer bırakır, büyük model bırakmaz.
**Karar:** Uzunluk her model için ayrı seçilir, varsayılan 8192 kalır. Seçenekler modelin dosyasındaki üst sınırla kesilir. Yanlarında, katman ve başlık sayısından hesaplanan fazladan bellek ve karta sığıp sığmadığı yazar. Aynı modele giden bütün istekler (cevap, belge okuma, görev planı, sınama, açık API) aynı uzunluğu kullanır; yoksa Ollama modeli her değişimde yeniden yüklerdi. Ollama'nın kendi ayarına dokunulmaz, uzunluk istekle gider.
**Alternatifler:** Tek genel ayar (büyük modeli gereksiz yavaşlatır), uzunluğu boş belleğe göre kendiliğinden seçmek (aynı soru başka anda başka sonuç verir ve model sık sık yeniden yüklenir).
**Sonuçlar:** Bellek hesabı tahmindir: bağlamın bir bölümünü kayan pencereyle tutan ya da sıkıştıran modellerde gerçek kullanım daha düşüktür. Küçük modeller uzun bağlamın ortasındaki bilgiyi kaçırabilir; uzunluk doğruluk demek değildir.

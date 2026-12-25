# ADR-0017: Projelerin bilgi sınırı

- **Durum:** Kabul edildi · **Tarih:** 2026-12-25

**Bağlam:** Proje dosyaları için 2.1'deki dizin yeterli, ama başka sohbetlerden görünmemeli.
**Karar:** Her projenin kendine ait bir havuzu olur. Bu havuz genel listede çıkmaz ve başka sohbete bağlanamaz; aramaya yalnızca projenin sohbetleri girer. Projede kaynak bulunmazsa asistan kendi bilgisiyle cevap verir; "yalnızca kaynaklardan cevapla" kuralı sohbette ayrıca seçilen havuz için geçerlidir. Proje silinince havuzu da silinir, sohbetleri listede kalır.
**Elenen:** Tek havuzda etiketle ayırmak (tek unutulan süzgeç bilgiyi sızdırır).
**Sonuç:** Aynı dosya iki projeye eklenirse iki kez dizinlenir.

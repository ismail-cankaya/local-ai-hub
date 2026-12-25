# ADR-0033: Derin araştırma

- **Durum:** Kabul edildi · **Tarih:** 2026-12-25

**Bağlam:** Rapordaki her iddia açılmış bir kaynağa bağlı olmalı. Küçük modelin kendiliğinden doğru aramayı yapması ve her cümleye kaynak koyması beklenemez.
**Karar:**
- Araştırma, `research` türünde bir arka plan görevidir (ADR-0031); durma, sürme ve sınır kuralları aynıdır.
- Model soruyu alt sorulara böler. Alt soruların metni internete aynen gidecek sorgudur; kullanıcı onaylamadan hiçbiri çıkmaz, onay kapatılamaz.
- Aramayı model değil servis yapar: her alt soru aranır, en çok üç sayfa açılır, cevap yalnızca bu sayfalardan yazılır. Arama özeti kaynak sayılmaz.
- Rapor bittikten sonra kod cümle cümle eler: kaynak göstermeyen, olmayan kaynağı gösteren ya da denetimde kaynağında bulunamayan cümle metinden çıkar, raporun sonunda "Doğrulanamayanlar" altında kalır.
- Çelişkiler ayrı bir soruyla aranır; iki yanı farklı kaynağa bağlı olmayan çelişki gösterilmez.
- Sonuç çalışma panelinde Markdown olarak açılır; numaralar sayfaların bağlantısıdır.
**Elenen:** Modelin araçlarla serbest araştırması (küçük modelde güvenilmez, sorgular önceden görülemez).
**Sonuç:** Rapor kısalabilir ama metindeki her cümlenin açılmış bir sayfası vardır. Bu, sayfanın doğru olduğunu ya da modelin denetiminin yanılmadığını göstermez.

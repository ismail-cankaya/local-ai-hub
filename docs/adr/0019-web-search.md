# ADR-0019: Web araması ve sayfa okuma

- **Durum:** Kabul edildi · **Tarih:** 2026-12-25

**Bağlam:** Arama, sorunun bir bölümünün bilgisayardan çıkması demektir. Açılan sayfalar güvenilmezdir.
**Karar:**
- Arama her mesajda ayrıca işaretlenir; işaret yoksa ya da sağlayıcı seçilmemişse hiçbir istek çıkmaz.
- Sağlayıcı: Tavily (ayda 1000 ücretsiz arama, kart istemiyor; 2026-12 itibarıyla) ya da kullanıcının SearXNG sunucusu. Brave ücretsiz katmanını kaldırdığı için eklenmedi.
- Dışarıya yalnızca kısa bir arama metni gider: ilk soruda sorunun kendisi, sonrakilerde modelin son iki sorudan yazdığı sorgu. Hafıza, talimat, dosya ve havuz metni sorguyu yazan isteğe girmez. Giden sorgu cevabın altında görünür.
- İlk beş sonuçtan en çok üç sayfayı servis kendisi açar. Yerel ve özel ağ adresleri bağlantı anında reddedilir (yönlendirmeden ve DNS'ten sonra), böylece bir sayfa servisi evdeki cihazlara yönlendiremez. Sayfa 3 MB ve 10 saniyeyle sınırlıdır, çerez ve betik yoktur.
- Mesajda bağlantı varsa arama yapılmaz, ilk üç bağlantı açılır; bunun için de işaret gerekir ama sağlayıcı gerekmez (3.2'de eklendi).
- Sağlayıcı anahtarı Windows'un veri korumasıyla (DPAPI) şifrelenir ve arayüze geri verilmez; yalnızca bilgisayarın kendisinden değiştirilir.
**Elenen:** Arama sonuç sayfalarını kazımak (kullanım koşulları, kırılganlık), sağlayıcının hazır cevabını kullanmak.
**Sonuç:** Anahtar başka bilgisayara taşınan yedekte açılamaz, yeniden girilir. JavaScript ile çizilen sayfalar okunamaz.

# ADR-0029: MCP bağlantıları

- **Durum:** Kabul edildi · **Tarih:** 2026-12-25

**Bağlam:** MCP sunucusu başkasının yazdığı koddur. Araç tanımı da modelin önüne giden bir metindir; sonradan değiştirilip içine talimat konabilir.
**Karar:**
- Resmî Go kitaplığı kullanılır (`modelcontextprotocol/go-sdk`); protokolün 2026-07-28 sürümünü ve eskilerini birlikte konuşur.
- Yerel sunucu bir program olarak açılır, uzak sunucuya HTTPS ile bağlanılır. Bağlantı yalnızca bilgisayardan eklenir ve değiştirilir.
- Her araç kapalı başlar. Açılınca tanımının özeti (ad, açıklama, girdi şeması) saklanır. Her bağlanışta tanımlar yeniden okunur; özeti tutmayan araç çalışmaz, yeniden onay ister.
- Düzey sunucunun ipucundan çıkar ama hiçbir zaman `read` olmaz: "yalnızca okur" diyen `network`, "yıkıcı değil" diyen `write`, gerisi `danger`.
- Bağlantının döndürdüğü içerik özel sayılır; başka bir araçla dışarı çıkacaksa yeniden sorulur. Aynı bağlantıya geri gitmesi yeniden sorulmaz.
- Anahtarlar DPAPI ile şifrelenir, arayüze geri verilmez. Yerel programa servisin bütün ortam değişkenleri değil, küçük bir listesi geçer.
- Program boşta 5 dakika kalınca, alt programlarıyla birlikte kapanır.
**Elenen:** Kendi istemcimizi yazmak; sunucunun "güvenli" ipucuna uyup sormadan çalıştırmak.
**Sonuç:** Yerel sunucu, kullanıcının yetkileriyle ve kapalı ortam olmadan çalışır; bu eklerken yazar. OAuth ile giriş isteyen uzak sunucular desteklenmez, anahtar gerekir. Araç tanımları bağlamın üçte birini aşarsa cevap üretilmez, kullanıcıdan araç kapatması istenir.

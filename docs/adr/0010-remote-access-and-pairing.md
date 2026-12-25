# ADR-0010: Uzaktan erişim ve eşleşme

- **Durum:** Kabul edildi · **Tarih:** 2026-12-25

**Bağlam:** Servis yalnızca 127.0.0.1'i dinler. Tailscale Serve dışarıdan geleni bu adrese iletir; servis yerel isteği uzaktan gelenden ayırmak zorunda.
**Karar:**
- İstek, `Host` yerel olduğunda **ve** hiçbir iletme başlığı (`X-Forwarded-*`, `Forwarded`, `Tailscale-*`) taşımadığında yereldir. Yerel istek bilgisayarın sahibidir, giriş istemez.
- Uzak istek yalnızca kullanıcının kaydettiği `*.ts.net` adresinden, `https` kaynağıyla kabul edilir. Funnel (herkese açık paylaşım) isteği her zaman reddedilir.
- Uzak cihaz eşleşmeden yalnızca arayüz dosyalarına, oturum sorusuna ve eşleşme ucuna ulaşır.
- Eşleşme kodu yalnızca bilgisayarda üretilir: 6 hane, 5 dakika, tek kullanım, 5 yanlışta iptal. QR kodu adresin `#` bölümünde taşır, böylece kayıtlara düşmez.
- Cihaz anahtarı `HttpOnly, Secure, SameSite=Strict` çerezdedir; veritabanında yalnızca SHA-256 özeti durur. İptal, açık akışları da anında keser.
- Eşleşme, cihaz iptali ve uzak adres ayarı yalnızca bilgisayardan yapılır.
**Elenen:** Tailscale kimlik başlığına güvenmek (aynı ağdaki her cihaz girebilirdi), kullanıcı adı ve parola.
**Sonuç:** Bilgisayarda çalışan başka bir program servise ulaşabilir; bu, 1.0'dan beri kabul edilen sınırdır. Sertifika sabitleme tarayıcıda yapılamaz, Android uygulamasıyla (3.0) gelir.

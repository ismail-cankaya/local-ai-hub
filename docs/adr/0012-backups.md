# ADR-0012: Yedekleme ve geri yükleme

- **Durum:** Kabul edildi · **Tarih:** 2026-12-25

**Bağlam:** Bütün geçmiş tek SQLite dosyasında. WAL kipinde dosyayı kopyalamak bozuk yedek verebilir.
**Karar:**
- Yedek `VACUUM INTO` ile alınır: çalışırken tutarlı, tek dosyadır. Yer: veri klasöründeki `backups/`.
- Günde bir kendiliğinden, istenince elle, şema değişmeden önce ve geri yüklemeden önce alınır. Yalnızca kendiliğinden alınanlar ayıklanır, son 14'ü kalır.
- Geri yükleme önce yedeği denetler (`quick_check`, şema numarası), sonra servisi süreç içinde yeniden açar ve dosyayı bağlantı kapalıyken değiştirir.
- Geri yüklenen veride cihaz kayıtları silinir. Yoksa yedekten sonra iptal edilmiş bir telefon geri gelirdi; telefonlar yeniden eşleşir.
- Yedek uçları yalnızca bilgisayardan kullanılır.
**Elenen:** Dosya kopyası, dış yedekleme aracı.
**Sonuç:** Yedek aynı diskte durur ve parolasızdır; disk bozulmasına karşı kullanıcı klasörü başka yere kopyalamalıdır.

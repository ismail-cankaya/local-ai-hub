# ADR-0044: Windows'ta kendiliğinden başlama, tepsi ve kurulum

- **Durum:** Kabul edildi · **Tarih:** 2027-01-01

**Bağlam:** Servis elle açılan bir pencerede çalışıyor; pencere kapanınca duruyor. Bilgisayar açılınca, giriş yapılmadan da telefondan ulaşılabilmeli. Anahtarlar kullanıcıya bağlı şifreli (ADR-0019), modeller kullanıcının klasöründe, modelin tarayıcısı kullanıcının ekranında açılıyor.
**Karar:**
- **Windows hizmeti yazılmaz.** Hizmet SYSTEM ile çalışsa kullanıcının verisine, şifreli anahtarlarına ve ekranına erişemez; kullanıcının yazabildiği bir programı SYSTEM ile çalıştırmak da yetki yükseltme açığıdır.
- **Tepsi programı** (`cmd/tray`) servisi penceresiz çalıştırır, çökerse artan aralıkla yeniden açar, çıktısını `veri/logs/hub.log` dosyasına yazar. Giriş yapılınca `HKCU\...\Run` kaydıyla açılır; yönetici izni istemez. Görev Yöneticisi'nden kapatma seçimine uyar.
- **Girişten önce çalışma isteğe bağlıdır:** Görev Zamanlayıcı'da açılışta çalışan, kullanıcının kendi yetkisini kullanan, parola saklamayan (S4U) bir görev. Yalnızca kurarken ve silerken yönetici izni istenir. Ollama kapalıysa görev onu da çalıştırır, ayarını değiştirmez.
- **Devir:** Giriş yapılınca tepsi programı görevdeki servisten yerini ister; servis süren cevap ve görev bitince kapanır, tepsi kendi oturumunda yenisini açar. Elle açılmış servise dokunulmaz, kapanması beklenir.
- Süreçler adı kapı numarasını taşıyan Windows olaylarıyla haberleşir (`stop`, `yield`, `tray`, `show`); ağ ucu açılmaz.
- **Kurulum programı** (`cmd/setup`) Go ile yazılmış tek dosyadır, iki programı içinde taşır. `%LOCALAPPDATA%\Programs\local-ai-hub` klasörüne kurar, Ayarlar > Uygulamalar'dan kaldırılır. Kaldırma yalnızca kendi dosyalarını siler; veri durur.

**Elenen:** Inno Setup ya da MSI (derlemek için ayrı program kurulmalı), servisin penceresiz derlenmesi (açtığı yardımcı programlar ekranda pencere gösterirdi).
**Sonuç:** Uygulama içinden güncelleme (ADR-0039) yalnızca servisi yeniler; tepsi programı kurulum dosyasıyla yenilenir. Giriş yapılmadan önce şifreli anahtarlar okunamayabilir; web araması ve bağlantılar girişe kadar çalışmayabilir.

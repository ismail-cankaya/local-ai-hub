# ADR-0039: Uygulama içinden güncelleme ve geri dönme

- **Durum:** Kabul edildi · **Tarih:** 2026-12-25

**Bağlam:** Yeni sürüm bilgisayara elle derlenip kuruluyor. Güncelleme telefondan da başlatılabilmeli; bilgisayarın başında kimse yokken bozuk bir sürüm asistanı kapatmamalı.
**Karar:**
- **Kaynak** deponun GitHub sürüm sayfasıdır: `update.json`, `local-ai-hub.exe`, `local-ai-hub.apk`. Yalnızca kullanıcı "Denetle" deyince sorulur; servis kendiliğinden internete çıkmaz.
- **İmza:** `update.json` sürümü ve dosyaların SHA-256 özetlerini taşır, Ed25519 ile imzalıdır. Açık anahtar derlenirken programa konur. Gizli anahtar kullanıcının bilgisayarında, deponun dışındadır; onu `scripts/release.ps1` üretir. Anahtarsız derlenen program kendini güncellemez ve bunu söyler.
- Yalnızca çalışandan **yeni** sürüm kurulur. Denenip geri alınan sürüm yeniden önerilmez.
- **Başlatıcı ayrı bir program değildir.** Elle açılan `local-ai-hub.exe` kuruluysa daha yeni sürümü (`veri/versions/<sürüm>/`) alt süreç olarak çalıştırır, yoksa kendisi servis olur. Yönetici izni gerekmez.
- **Deneme:** yeni sürüm 3 dakika içinde kendi sürüm numarasıyla sağlık cevabı vermeli ve 20 saniye ayakta kalmalıdır. Yoksa kapatılır, eskisi açılır. Deneme sırasında bilgisayar kapanırsa en çok iki kez denenir.
- **Veri:** eski program, veritabanının şeması kendisinden yeniyse şema değişmeden hemen önce alınan yedeği yerine koyar; değişmiş veritabanı `backups` klasöründe durur. Şema değişmediyse veriye dokunulmaz.
- **Android:** APK servisle birlikte iner ve telefona servisten gider. Android paketi ancak kurulu uygulamayla aynı anahtarla imzalıysa kurar ve son onayı kendisi sorar. Android eski sürüme dönmeye izin vermez; telefonda geri dönüş yoktur.

**Elenen:** Kendiliğinden denetleme ve kurma, ayrı başlatıcı program (iki dosyanın güncellenmesi gerekir), yalnızca özet dosyası (hesabı ele geçiren onu da değiştirir).
**Sonuç:** Gizli anahtar kaybolursa yeni anahtarla derlenen sürüm bir kez elle kurulur.

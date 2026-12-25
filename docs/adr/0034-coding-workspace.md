# ADR-0034: Proje klasöründe çalışma

- **Durum:** Kabul edildi · **Tarih:** 2026-12-25

**Bağlam:** Model bir projede hata düzeltip test çalıştırmalı; kullanıcı onaylamadan asıl klasörde tek dosya bile değişmemeli. Projenin testi de modelin değiştirdiği kodu çalıştırır.
**Karar:**
- Seçilen klasör, servisin veri klasöründe iki kez kopyalanır: `base` (ilk hâli) ve `work` (modelin çalıştığı). Model araçları yalnızca `work` içine erişir; yol dışına çıkışı `os.Root` engeller.
- `.git`, bağımlılık ve derleme klasörleri ile `.env`, anahtar ve sertifika dosyaları kopyalanmaz.
- Fark `base` ile `work` arasındadır. Kullanıcı dosya dosya onaylar; onay, gördüğü içeriğin özetiyle gider. Asıl dosya bu arada değiştiyse hiçbir dosya yazılmaz. Yazmadan önce eski hâlleri veri klasöründe saklanır.
- Kod sohbetinde yalnızca kod araçları vardır; web ve bağlantı araçları kapanır, böylece kod dışarı taşınamaz.
- Model serbest komut çalıştıramaz. Yalnızca kullanıcının yazdığı test komutunu, ayrı bir WSL2 dağıtımında (Alpine) çalıştırabilir: ağ yok, Windows diskleri yok, yetkisiz kullanıcı, 2 GB bellek, 256 süreç, 5 dakika.
- Bağımlılık kuran hazırlık komutu ağ ister. Onu yalnızca kullanıcı başlatır ve modelin değiştirmediği ilk kopyada çalışır.
- Kullanıcının kendi WSL dağıtımlarına ve WSL ayarlarına dokunulmaz.
**Elenen:** Docker (Docker Desktop'ın açık olmasını ister); asıl klasörde çalışıp git ile geri almak (onaydan önce değişir); modele serbest komut satırı.
**Sonuç:** WSL2 kurulu değilse düzenleme ve fark çalışır, test çalışmaz. Bütün WSL dağıtımları aynı çekirdeği paylaşır: bu, düşman koda karşı sanal makine düzeyinde bir duvar değildir.

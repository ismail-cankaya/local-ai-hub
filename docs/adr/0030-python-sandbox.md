# ADR-0030: Kapalı Python

- **Durum:** Kabul edildi · **Tarih:** 2026-12-25

**Bağlam:** Modelin yazdığı kod güvenilmezdir. Bilgisayarda doğrudan çalıştırılamaz; kapalı bir ortam da kurulum ve yönetici izni istememelidir.
**Karar:**
- Kod tarayıcıda, Pyodide ile çalışır. Çerçevenin kendi kökeni yoktur; içerik kuralı her bağlantıyı yasaklar. Pyodide'ın kendi dosyaları ve kullanıcının dosyaları çerçeveye bellekten verilir, bu yüzden ağ hiç açılmaz.
- Kod ayrı bir iş parçacığında çalışır; 30 saniyede bitmezse çerçeve kaldırılır. Her çalıştırma sıfırdan başlar.
- İşi, uygulamanın görünen ilk ekranı alır (`/events` üzerinden duyurulur). 30 saniye içinde ekran çıkmazsa araç hata döner.
- Çekirdek programla gelir. pandas, numpy, matplotlib ve openpyxl, kullanıcı isterse arayüzden kurulur; sürüm ve özetleri sabittir.
- Tablo dosyalarının aslı saklanır. Excel sayfaları ayrıca CSV olarak verilir ki ek paket olmadan da okunsun.
- Araç `execute` düzeyindedir: kod gösterilir ve her seferinde sorulur.
**Elenen:** Bilgisayardaki Python; Docker (yönetici ve ağır kurulum); kodu ana sayfanın iş parçacığında çalıştırmak (servise ulaşabilirdi).
**Sonuç:** Program yaklaşık 13 MB büyür. Arka plan görevleri bu ortamı kullanamaz, onlar için 5.6'daki ortam gerekir. Bellek sınırı yoktur; aşırı bellek isteyen kod sekmeyi kapatabilir. Bu sürümden önce eklenen tablolar yalnızca metin olarak verilir.

# ADR-0038: remote-control köprüsü

- **Durum:** Kabul edildi · **Tarih:** 2026-12-25

**Bağlam:** Asistan ses, medya, uyku ve uygulama açma işlerini yapabilmeli. Bunların hepsi remote-control'ün Windows ajanında var.
**Karar:**
- Servis, ajana telefon gibi **eşleşmiş bir kumanda** olarak bağlanır ve onun yayımlanmış protokolünü (v1) kullanır. remote-control'de hiçbir şey değişmez, ondan kod alınmaz; yalnızca doğrulama kodunun sınama verileri kopyalandı (`361b891`).
- Bağlantı yalnızca `127.0.0.1` adresinedir. Eşleşme elle kod yoluyla yapılır: iki ekrandaki sayı aynıysa iki tarafta da onaylanır. Sertifikanın parmak izi sabitlenir, anahtar Windows'un veri korumasıyla şifreli saklanır.
- Yönetim kanalı kullanılmaz; asistan kendi eşleşmesini kendisi onaylayamaz.
- Bağlantı her iş için açılıp kapanır. Ajan kapalıysa araç bunu söyler; iki uygulama birbirini beklemez.
- Protokolün yalnızca beş işi araç olur: durum (okuma), ses ve medya (yazma), uygulama açma ve güç (çalıştırma). Güçte yalnızca uyku ve kilit vardır. Kapatma, dosya, tuş gönderme ve ekran bilerek dışarıda kaldı.
- Araçlar yalnızca bilgisayarın sahibine açıktır.

**Elenen:** Eylemleri burada yeniden yazmak (iki uygulama aynı işi farklı yapar); yönetim anahtarını okuyup eşleşmeyi kendiliğinden onaylamak (kullanıcının onayını atlar).

# ADR-0043: Ders notundan çalışma seti

**Durum:** Kabul edildi (2026-12-27)

## Bağlam
Kullanıcı ders notundan bilgi kartı, soru ve dinlenebilir özet ister. Küçük yerel modeller notta olmayan bilgiyi kolayca ekler; yanlış cevap ezberletmek hiç kart üretmemekten kötüdür.

## Karar
- Çalışma seti bir dosyadan üretilir: bilgi kartı, çoktan seçmeli soru ya da özet. Not parçalara ayrılır, istenen sayı parçalara dağıtılır, her parça ekran kartı sırasında ayrı sorulur.
- **Her madde nota bağlıdır.** Model her madde için nottan aynen bir alıntı verir. Servis alıntıyı notta arar (büyük-küçük harf, boşluk ve noktalama farkı sayılmaz). Bulunmayan madde atılır.
- Cevaptaki her sayı alıntının bölümünde geçmelidir ve cevap alıntının bulunduğu bölümle en az bir sözcük kökü paylaşmalıdır; yoksa madde atılır.
- Eksik kalan sayı için en çok bir tur daha sorulur. Yine eksikse set eksik haliyle biter ve kaç maddenin atıldığı söylenir.
- Kaydedilen alıntı modelin yazdığı değil, nottaki asıl metindir. Arayüz notu o yerde açar.
- Şıklar servis tarafından karıştırılır; küçük modeller doğru şıkkı hep başa koyar.
- **Tekrar:** Bilinen madde sırayla 1, 3, 7, 16 ve 35 gün sonra yeniden sorulur; bilinmeyen başa döner.
- **Sesli özet:** Özetin cümleleri 4.1'deki sesli okuma ile okunur.
- Set durdukça notun dosyası silinmez; bağlar kopmaz.

## Sonuçlar
- Denetim alıntının varlığını kanıtlar, cevabın alıntıdan doğru çıkarıldığını kanıtlamaz. Bu yüzden alıntı her cevabın yanında görünür.
- Yalnızca "Doğru" ya da "Evet" gibi cevabı olan sorular atılır.
- Taranmış, yazısı olmayan nottan set çıkmaz.

**Güncelleme (2027-01-01):** Soru setinde model önce alıntıyı yazar, soru şemayla soru işaretine zorlanır ve isteme bir örnek eklenir. Küçük model bunlar olmadan "Doğru" cevaplı cümleler yazıyordu.

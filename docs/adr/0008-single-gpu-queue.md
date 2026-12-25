# ADR-0008: Ekran kartı için tek sıra ve uygunluk hesabı

- **Durum:** Kabul edildi · **Tarih:** 2026-12-25

**Bağlam:** 8 GB karta iki model birden sığmıyor. Aynı anda iki sohbet farklı model isterse motor modelleri değiştirip duruyor.
**Karar:** Servis aynı anda tek üretim yürütür, sonraki istek sırada bekler ve arayüz bunu gösterir. Üretim sürerken kart boşaltılamaz. Uygunluk dosya boyutundan hesaplanır: gereken bellek boyutun 1,13 katı, kullanılabilir kart belleği toplamın %75'i sayılır.
**Dayanak:** Bu bilgisayardaki iki ölçüm (8192 bağlam): 5,77 GB'lık model 6,5 GB istedi ve 5,1 GB'ı karta sığdı; 4,36 GB'lık model 4,8 GB istedi ve tamamen sığdı.
**Sonuç:** Hesap tahmindir; kesin durum model yüklenince "kartta / işlemcide" olarak gösterilir. Open WebUI bu sıraya dahil değildir.

# ADR-0023: Çevrimdışı okuma ve sıra

- **Durum:** Kabul edildi · **Tarih:** 2026-12-25

**Bağlam:** Telefon bilgisayara her zaman ulaşamaz. Ulaşıp cevabını alamadığı istek yinelenince aynı soru iki kez sorulmamalıdır.
**Karar:**
- Servisin cevapları olduğu gibi, eşleşme anahtarıyla aynı şifreli kasada durur. Son 20 sohbet açılmasa da indirilir, en çok 50 kopya tutulur; bilgisayarda silinen sohbetin kopyası ilk eşitlemede silinir. Görsel ve dosyaların kendisi saklanmaz.
- Kasa Android yedeğine girmez. Eşleşme telefondan ya da bilgisayardan kaldırılınca kopyalar ve sıra da silinir.
- Yeni sohbetin ve mesajın kimliğini telefon üretir. Servis bildiği kimliği yeniden kaydetmez, `duplicate` döner.
- Bağlantı yokken yazılan sorular yazıldığı sırayla gider. Reddedilen soru sırada kalır, aynı sohbetin sonrakileri onu bekler.
**Elenen:** Telefonda ikinci bir veritabanı (aynı sorguları iki yerde yazmak); zamana ya da metne bakarak yineleneni ayıklamak.
**Sonuç:** Sıra uygulama açılınca gider, kapalıyken kendiliğinden gitmez. Dosya eki ve düzenleme bağlantı ister.

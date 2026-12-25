# ADR-0005: İstemciden bağımsız üretim ve SSE

- **Durum:** Kabul edildi · **Tarih:** 2026-12-25

**Bağlam:** Sayfa yenilenince ya da telefonun bağlantısı kopunca cevap kaybolmamalı.
**Karar:** Her üretim bir "çalışma"dır (`run`) ve isteği başlatan bağlantıdan bağımsız sürer. Akış SSE'dir. Her bağlantı önce o ana kadarki metnin tamamını (`snapshot`), sonra yeni parçaları (`delta`), en sonda `done` olayını alır.
**Elenen:** `Last-Event-ID` ile parça numarası tutmak: her parçayı saklamak gerekir, kazanç küçük. WebSocket: yalnızca sesli sohbette gerekli.
**Sonuç:** Yeniden bağlanan istemci metni baştan kurar; eksik ya da yinelenen parça olamaz. Metin yarım saniyede bir veritabanına yazılır. Servis üretim sırasında kapanırsa yarım metin kalır, çalışma `interrupted` olur.

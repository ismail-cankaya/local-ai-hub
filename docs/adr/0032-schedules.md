# ADR-0032: Zamanlanmış görevler ve klasör tetikleyicisi

- **Durum:** Kabul edildi · **Tarih:** 2026-12-25

**Bağlam:** Görev belli saatte ya da klasöre dosya gelince başlamalı. Bilgisayar o sırada kapalı veya uykuda olabilir.
**Karar:**
- Saatleri servis kendi tutar, 30 saniyede bir bakar; Windows Görev Zamanlayıcı kullanılmaz (yönetici izni ve ikinci bir doğruluk kaynağı istemez).
- Kaçan zaman, servis açılınca bir kez çalışır; kaç gün kaçtığı fark etmez. 10 dakikadan çok geciken görev bunu kartında ve bildiriminde söyler.
- Aynı zaman iki kez çalışmaz: görev önce kendi zamanıyla kaydedilir, sonra sıradaki zaman yazılır; arada kapanırsa kayıtlı görev bulunur.
- Önceki çalışma bitmediyse zamanlı görev o seferi atlar ve bunu yazar; dosya görevi bekler, dosya kaybolmaz.
- Klasörde kurulum anında duran dosyalar başlatmaz. Boyu ve tarihi iki bakışta aynı kalan yeni ya da değişen her dosya bir görev başlatır; içeriği okunup adımlara eklenir, klasöre hiçbir şey yazılmaz.
- Web araması iznini kullanıcı kurarken verebilir. Özel içerik (dosya, hafıza) girdiyse arama yine sorar (ADR-0028); bu yüzden dosya görevinde bu seçenek yoktur.
**Elenen:** Cron yazımı (kullanıcı için anlaşılmaz); dosya sistemi bildirimi (ağ sürücüsünde ve kapalıyken kaçırır).
**Sonuç:** Servis kapalıyken hiçbir görev çalışmaz; bilgisayar uyandırılmaz.

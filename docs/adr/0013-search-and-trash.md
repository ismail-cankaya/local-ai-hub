# ADR-0013: Arama, çöp kutusu ve talimatlar

- **Durum:** Kabul edildi · **Tarih:** 2026-12-25

**Karar:**
- Arama FTS5 ile, kendi metnini taşıyan ayrı bir tabloda yapılır. Dış içerikli tablo `rowid`'ye bağlanır, yedekteki `VACUUM` ise onu değiştirebilir.
- Dizin tetikleyicilerle güncellenir: soru yazılınca, cevap bitince, başlık değişince. Akan cevap her yarım saniyede yeniden dizinlenmez.
- Türkçe için `ı` ve `İ` harfleri `i` sayılır, öteki işaretleri FTS5 kaldırır. Kelimeler baştan eşleşir, böylece "kitap" aranınca "kitaplar" da bulunur.
- Silinen sohbet çöp kutusuna gider. Kendiliğinden boşaltma yoktur; kalıcı silme ayrı ve onaylı bir işlemdir.
- Talimat sırası: sistem metni, genel talimat, asistanın talimatı. Hepsi bağlam hesabına girer.
**Elenen:** `LIKE` araması (büyük geçmişte yavaş, sıralamasız), 30 günde kendiliğinden silme.
**Sonuç:** Kalıcı silinen sohbet alınmış yedeklerde kalır.

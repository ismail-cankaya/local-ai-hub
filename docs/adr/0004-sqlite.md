# ADR-0004: SQLite

- **Durum:** Kabul edildi · **Tarih:** 2026-12-25

**Karar:** Bütün kayıtlar tek SQLite dosyasında, WAL kipinde. Sürücü `modernc.org/sqlite`: C derleyicisi istemez, FTS5 içerir. Şema numaralı geçişlerle ilerler. Her kayıtta `user_id` bulunur. Mesajlar `parent_id` ile ağaçtır.
**Elenen:** PostgreSQL (ayrı kurulum), `mattn/go-sqlite3` (C derleyicisi ister).
**Sonuç:** Yazma tek bağlantıdan yapılır; tek kişilik kullanımda yeterli.

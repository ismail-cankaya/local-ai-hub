# Servis: Kod Açıklaması

## Özet
Tek Go programı. API'yi ve web arayüzünü sunar, veriyi SQLite'ta tutar.
- Derleme: `scripts/build.ps1` · Test: `go test ./...`
- `cmd/hub`: giriş noktası · `internal/config`: ayarlar · `internal/store`: veritabanı · `internal/api`: HTTP · `internal/webui`: gömülü arayüz

## Detaylı
- **config:** Yerel olmayan adresi reddeder (ADR-0006). Veri varsayılan olarak `%LOCALAPPDATA%\local-ai-hub` klasöründedir.
- **store:** `migrations/` altındaki dosyalar sırayla uygulanır; `user_version` uygulanan dosya sayısıdır. Yayımlanmış bir geçiş dosyası değiştirilmez. Tek bağlantı kullanılır, bu yüzden bir işlem açıkken `s.db` ile ayrıca sorgu yapılmaz.
- **api:** `guard` her istekte adres ve kaynağı denetler. `web` uzantısız yollarda `index.html` döner.

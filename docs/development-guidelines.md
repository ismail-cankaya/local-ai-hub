# Geliştirme Kuralları

remote-control projesindeki yöntemin sürüm numaralı hâli.

## Git
- Ana sürüm dalı `release/1`; her parça kendi dalında: `feature/1.0.1-ollama-chat`, düzeltme `fix/1.1.2-download-resume`.
- Parça bitince `release/X` dalına `--no-ff` ile girer. Sonra kullanıcı onayıyla `test`, yine onayla `main`.
- Çalışma dallarında commit ve push serbest. `test` ve `main` için açık onay gerekir.
- Conventional Commits, açıklama Türkçe, kapsam parça adı: `feat(server): …`, `fix(web): …`.
- Yapay zekâ imzası eklenmez. Testi kırık kod commit edilmez: parça `scripts/ship.sh` ile kapatılır, testler geçmezse commit ve push yapmaz.

## Adım sırası
1. Sürüm dosyası (`docs/releases/`): amaç, kapsam, kabul ölçütleri.
2. Mimari seçim varsa karar kaydı (`docs/adr/`).
3. Başarısız test, kod, geçen test, commit.
4. Sürüm sonunda "Elle denenecekler" listesi ve gerçek deneme sonucu.

## Belgeler
- `docs/README.md` güncel durumu gösterir.
- Her projenin kodu kendi `docs/code-overview.md` dosyasında anlatılır, kodla aynı commit'te güncellenir.
- Yön veren istemler `docs/prompts/sessions/` altında aynen tutulur.

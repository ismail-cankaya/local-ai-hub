# AGENTS.md

Yerel modellerle çalışan kişisel asistan. Monorepo: `server/` (Go), `web/` (React), `protocol/` (OpenAPI), `docs/`. Dosya, klasör ve dal adları İngilizce; belgeler ve arayüz Türkçe.

1. **Durum:** `docs/README.md`
2. **Kurallar:** `docs/development-guidelines.md`; kod yazmadan ve commit atmadan önce oku.

## Kesin kurallar

- Commit mesajına yapay zekâ imzası, `Co-Authored-By` ya da "Generated with" satırı eklenmez.
- `test` ve `main` dallarına merge ve push yalnızca kullanıcının o işlem için açık onayıyla.
- Servis yalnızca 127.0.0.1'i dinler. Ollama'nın ayarı değiştirilmez.
- Kullanıcı istemeden model indirilmez.

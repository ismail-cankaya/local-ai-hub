# local-ai-hub

Bilgisayarındaki yerel yapay zekâ modelleriyle çalışan kişisel asistan. Tek bir Go servisi web arayüzünü sunar, sohbetleri saklar ve Ollama'ya bağlanır. Veri bilgisayardan çıkmaz.

- Durum ve belgeler: [docs/README.md](docs/README.md)
- Kurallar: [docs/development-guidelines.md](docs/development-guidelines.md)

## Çalıştırma

Gerekenler: Go 1.27+, Node 24+, çalışan Ollama 0.35.0+.

```powershell
./scripts/build.ps1            # web arayüzünü ve servisi derler
./scripts/start.ps1            # başlatır ve http://127.0.0.1:7410 adresini açar
```

Kurulum dosyası: `./scripts/installer.ps1 -Version <sürüm>` → `dist/<sürüm>/local-ai-hub-setup.exe`. Kurulunca Windows açılışında kendiliğinden başlar ve tepside durur.

Bütün testler: `./scripts/test.ps1`

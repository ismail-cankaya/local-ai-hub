# Servis: Kod Açıklaması

## Özet
Tek Go programı. API'yi ve web arayüzünü sunar, veriyi SQLite'ta tutar.
- Derleme: `scripts/build.ps1` · Test: `go test ./...`
- `cmd/hub`: giriş noktası · `internal/config`: ayarlar · `internal/store`: veritabanı · `internal/api`: HTTP · `internal/webui`: gömülü arayüz

## Detaylı
- **config:** Yerel olmayan adresi reddeder (ADR-0006). Veri varsayılan olarak `%LOCALAPPDATA%\local-ai-hub` klasöründedir.
- **store:** `migrations/` altındaki dosyalar sırayla uygulanır; `user_version` uygulanan dosya sayısıdır. Yayımlanmış bir geçiş dosyası değiştirilmez. Tek bağlantı kullanılır, bu yüzden bir işlem açıkken `s.db` ile ayrıca sorgu yapılmaz.
- **api:** `guard` her istekte adres ve kaynağı denetler. `web` uzantısız yollarda `index.html` döner.
- **access:** Eşleşme kodu, cihaz kimliği, iptal (ADR-0010). `tailscale.go` yalnızca okur, Tailscale ayarını değiştirmez.
- **Yerel ve uzak:** `guard` isteği ayırır, `callerOf` sonucu verir. Yönetim uçları `localOnly` ile sarılır.
- **Eşitleme:** Sohbeti değiştiren işlemler `store.change` ile yazılır, yoksa öteki cihazlar duymaz (ADR-0011).
- **Yedek:** `store/backup.go` (ADR-0012). Geri yükleme bir sonraki `Open` çağrısında uygulanır; `Restart` servisi süreç içinde yeniden açar.
- **Arama:** `search` tablosunu tetikleyiciler doldurur (ADR-0013). `foldRune` harfleri birebir çevirmeli, yoksa alıntının yeri kayar.
- **Dallar:** `Siblings` aynı üst mesaja bağlı seçeneklerdir; `SelectBranch` seçilen dalın en yeni ucuna iner.
- **Talimat:** `store.Instructions` genel ve asistan talimatını birleştirir, `runs/context.go` bağlamdan düşer.
- **Görsel:** `store/images.go` ve `runs.route` (ADR-0014). Görsel baytları ancak bağlama sığan mesajlar için okunur.
- **Belge:** `documents` metni yer adıyla çıkarır, `runs/files.go` bağlama sığdırır ya da parça parça okutur (ADR-0015).
- **Gizli istek:** `runs/screen.go` belge metninden asistana yazılmış cümleleri ayırır; `messages.flagged` kullanıcıya gösterilir (ADR-0046). Yeni kalıp eklenince iki örnek listesi de sınanmalı.
- **Hesap:** `documents/figures.go` tablo dosyasının toplam, ortalama ve dökümünü kodla çıkarır, `runs/figures.go` numaralı kaynak yapar (ADR-0045). `numbers.go` sayı yazımını sütuna bakarak anlar.
- **Bilgi havuzu:** `knowledge` klasörleri dizinler ve arar, `runs/sources.go` bulunanları numaralayıp soruya ekler (ADR-0016).
- **Proje:** `store/projects.go`; her projenin yalnızca kendine açık bir havuzu vardır (ADR-0017).
- **Hafıza:** `runs/memory.go` komutu tanır ve öneri sorar; `store.Instructions` onaylı hatıraları isteme ekler (ADR-0018).
- **websearch, secret:** arama sağlayıcıları ve sayfa okuyucu (özel ağ adreslerini açmaz); anahtar DPAPI ile şifreli. `runs/web.go` sorguyu yazar ve sayfaları isteme ekler (ADR-0019).
- **artifacts:** seçili bölümü modele yazdırır, yerine kendisi koyar. Önizleme `api/artifacts.go`, kapalı kipte (ADR-0020).
- **store/notifications.go:** uzun süren ya da `notify: true` ile sorulan cevabın haberi. Kayıt, iş süren işlerden çıkmadan yazılır; `running: false` gören istemci haberi de almıştır.
- **internal/helpers:** yardımcı program ve modellerin kurulumu; programı isteyince açan, boşta kapatan `Server` (ADR-0024).
- **internal/speech:** yazıya dökme ve modelleri kullanıcının kayıtlarıyla ölçme.

- **internal/voice:** cevabı okunacak cümlelere bölme (`text.go`) ve seslendirme (ADR-0025).

- **Sesli soru:** mesajdaki `spoken`, yalnızca o cevabın talimatına kısa ve biçimsiz konuşma isteği ekler (ADR-0026).

- **internal/paint:** görsel sırası ve stable-diffusion.cpp (ADR-0027); `api/pictures.go`, `store/pictures.go`.

- **paint/edit.go:** düzenleme, seçilen alanı özgün görselle birleştirme, büyütme.

- **internal/tools:** araç tanımı, açık/kapalı ayarı, hesap makinesi.
- **runs/tools.go, permissions.go, builtin.go:** araç döngüsü, izin kuralı (ADR-0028) ve servisin araçları.

- **connections:** MCP sunucularına bağlanır (yerel program ya da HTTPS), araç tanımlarının özetini saklar, onaylı araçları `tools.Box`a katar (ADR-0029).
- **sandbox:** `run_python` aracı. İşi `/events` ile duyurur, açık bir ekran alıp kapalı çerçevede (`frame.html`) çalıştırır, sonucu geri gönderir (ADR-0030).
- **jobs:** Arka plan görevleri ve derin araştırma: plan, adımlar, sınırlar, rapor ve kaynak denetimi; açılışta `Resume` sürdürür (ADR-0031).
- **schedule:** Zamanı ya da dosyası gelen görevi başlatır; kaçanı açılışta bir kez çalıştırır (ADR-0032). `Edit` açık/kapalı durumunu ve aynı klasörde bekleyen dosyaları korur.
- **workspace:** proje klasörünün kopyası, fark, onayla yazma, `refresh.go` ile kopyayı yenileme (ADR-0048) ve kod araçları; `wsl_windows.go` testin çalıştığı kapalı WSL2 ortamı (ADR-0034).
- **Kişiler (`store/users.go`, `api/users.go`, `api/guard.go`):** roller, günlük sınır, süre, paylaşım. Her uç `api.go` içindeki listede düzeyiyle yazılır; `userOf(r)` isteğin sahibidir (ADR-0035).
- **Uygulamalara açık API (`apps/`, `store/apps.go`, `api/apps.go`):** `/v1` ve `/mcp`, `guard` içinde cihaz denetiminden önce ayrılır ve yalnızca uygulama anahtarıyla açılır (ADR-0036).
- **Beceriler (`store/skills.go`, `runs/skills.go`):** adımlar mesajla birlikte kopyalanır; `use_skill` yalnızca izin verilenleri gösterir (ADR-0037).
- **remote-control köprüsü (`bridge/`):** `client.go` protokolü, `bridge.go` eşleşmeyi, `tools.go` beş aracı tutar (ADR-0038).
- **update, cmd/release:** İmzalı sürüm bildirimi, indirme, başlatıcı ve geri dönme (ADR-0039). `main` önce başlatıcıdır; kurulu daha yeni sürümü `-worker` ile alt süreçte açar, yoksa servisi kendisi çalıştırır.
- **desktop, cmd/tray, cmd/setup:** Tepsi programı, açılışta başlama, kurulum ve kaldırma (ADR-0044). `signal.go` süreçler arası istekleri, `supervisor.go` servisi ayakta tutmayı, `tray.go` simgeyi, `install.go` dosya ve kayıtları tutar. Kısayolun adı eski "Yerel asistan" kısayolundan bilerek farklıdır.
- **browser:** Modelin gezdiği Chrome ya da Edge penceresi (ADR-0041): `cdp.go` tarayıcıyla konuşur, `proxy.go` tek ağ çıkışıdır, `page.js` sayfayı okur ve durulacak öğeleri tanır, `judge` veri gönderen istekleri durdurur.
- **export:** Markdown metnini Word (`word.go`), sunum (`slides.go`) ve yazdırılacak sayfa (`page.go`) yapar; ortak ara yapı `blocks.go` (ADR-0042). Kullanıcının kendi görsellerini `picture.go` gömer, konuşmacı notlarını `slides.go` ayırır (ADR-0050). PDF'yi `browser/print.go` yazdırır.
- **study:** Ders notundan kart, soru ve özet çıkarır (ADR-0043). `locate.go` alıntıyı notta arar; bulunamayan madde atılır.
- **engine, engine/ollama:** Motor arayüzü ve Ollama uygulaması (ADR-0003). Her çağrıdan önce sürüm denetlenir. `done` gelmeden biten akış hata sayılır.
- **runs:** Üretimi yürütür (ADR-0005). Sıra önemlidir: önce sonuç kaydedilir, sonra `done` yayımlanır. `context.go` geçmişi bağlama sığdırır; parça sayısı tahminîdir ve bilerek yüksektir. Uzunluk modele göre seçilir; motora giden her istek `ContextTokens(model)` kullanır (ADR-0049).
- **Açılış sırası:** Kapı alınmadan eski üretimler `interrupted` yapılmaz, yoksa ikinci kopya çalışan servisi bozardı.
- **library:** Model indirmeleri (ADR-0007). Katmanların toplamı ilerlemeyi verir; her yeni katmanda boş alan denetlenir.
- **hardware:** `nvidia-smi` ve Windows çağrılarıyla salt okunur ölçüm. Uygunluk sınırı `limits.go` içinde, dayanağı ADR-0008'de.
- **evals:** Yan yana deneme ve Türkçe sınama (ADR-0009). Hız, motorun bildirdiği saf üretim süresinden hesaplanır.
- **Ekran kartı sırası:** `runs.Manager` tek yer tutar; sohbet `acquire`, sınama `Exclusive` ile aynı sırayı kullanır.

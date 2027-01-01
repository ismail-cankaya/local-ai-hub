# Web: Kod Açıklaması

## Özet
React 19 arayüzü. Derlemesi servisin içine gömülür (`server/internal/webui/dist`).
- Geliştirme: servis açıkken `npm run dev` · Denetim ve test: `npm run check`
- `src/api.ts`: uçlar ve akış · `src/hooks.ts`: durum · `src/App.tsx`: sayfa · `src/locales/tr.json`: bütün metinler

## Detaylı
- **Akış:** `followRun` her `snapshot` olayında metni baştan kurar, bu yüzden yeniden bağlanmada yineleme olmaz. Parçalar ekran yenilenme hızında çizilir.
- **Yenileme:** `useConversation` son mesajı `running` görürse akışa kendiliğinden bağlanır.
- **Eşitleme:** `useLiveSync` yalnızca görünen sekmede bağlı kalır; sekme dönünce her şey yenilenir.
- **Oturum:** Servis 401 dönerse `hub:unpaired` olayı yayımlanır ve eşleşme ekranı açılır.
- **Sohbet listesi:** `Sidebar.tsx`; arama yazılınca listenin yerini sonuçlar alır.
- **Görsel:** `image.ts` dosyayı tarayıcıda küçültür, servise yalnızca sonucu gider.
- **Dosya:** `Composer` ekler, `FilePage` okunan metni gösterir.
- **Bilgi havuzu:** `Knowledge.tsx`; cevaptaki [1] numaralarını `citations.ts` düğmeye çevirir.
- **Proje:** `Projects.tsx`, kalıplar `templates.ts`.
- **Hafıza:** `Memory.tsx`; öneri kartı sohbetin altında çıkar.
- **Web araması:** ayar `WebSearch.tsx`, mesaj başına işaret `Composer.tsx`; giden sorgu cevabın altında.
- **Çalışma paneli:** `Artifact.tsx`; cevaptan ve kod bloğundan açılır. Mermaid `vite.config.ts` ile `vendor/` altına konur.
- **audio.ts, useRecorder.ts:** mikrofon kaydı ve 16 kHz WAV'a çevirme. **Speech.tsx, Helpers.tsx:** kurulum listesi ve model ölçümü.

- **speaker.ts, Voice.tsx:** cevabı sırayla çalma; ses ve hız ayarı.

- **endpointer.ts, talk.ts, TalkBar.tsx:** konuşma algılama, sesli sohbet döngüsü ve çubuğu; `public/capture.js` mikrofonun ham sesini verir.

- **Pictures.tsx:** görsel isteme, sıra ve galeri.

- **PictureEditor.tsx, mask.ts:** görsel düzenleme ve fırçayla alan seçme.

- **Calls.tsx, Tools.tsx:** araç çağrıları, onay kartı, araç ayarı ve kayıt.

- **Bağlantılar:** `Connections.tsx` sayfa, `recipes.ts` hazır tarifler; paket sürümleri sabittir.
- **Python:** `python.ts` duyurulan işi alır, Pyodide'ı kapalı çerçeveye bellekten verir, süre dolunca çerçeveyi kaldırır.
- **Jobs.tsx:** Görevler sayfası ve sohbetin sonundaki görev kartı.
- **Kod (`Code.tsx`):** çalışma açma formu, kapalı ortamın kurulumu ve sohbetteki değişiklik kartı. Onay, görülen farkın özetiyle gider.
- **Kişiler ve paylaşım (`Users.tsx`, `Share.tsx`):** kişi yönetimi web'de yalnızca bilgisayarda görünür (telefonda uygulamadan, ADR-0047); `/shared/…` sayfası oturum açmadan önce çizilir. Yetkisiz alanlar `allowed()` ile boş görünür.
- **Uygulamalar (`Apps.tsx`):** anahtar, sınır, kullanım kaydı ve bağlantı tarifi; yalnızca bilgisayarda.
- **Beceriler (`Skills.tsx`)** Asistanlar sayfasında, **köprü (`Bridge.tsx`)** Bağlantılar sayfasındadır.
- **Dil:** `i18n.ts` seçilen dili tarayıcıda saklar; `locales/tr.json` ve `en.json` anahtarları aynı olmalıdır. Telefon bu iki dosyanın kopyasını `mobile/assets/` içinde kullanır.
- **Study.tsx:** Ders notundan set hazırlama, kart ve soru tekrarı, özet dinleme. `FilePage` alıntıyı adresteki bölümde işaretler.
- **Güvenlik:** Model çıktısında ham HTML işlenmez, görsel yerine bağlantı gösterilir.
- **Hata metni:** Servis yalnızca kod gönderir; `error.<kod>` anahtarı dil dosyasındadır.
- **Tasarım:** İznik çinisi renkleri. Soru, cevabının başlığıdır; balon yoktur. Yazı tipi pakete dahildir, dışarıdan yüklenmez.

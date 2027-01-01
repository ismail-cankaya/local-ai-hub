# Mobil kodu

- **lib/api.dart:** istekler, hata kodları, eşleşme ve olay akışı. Yalnızca `https` adres kabul edilir (ADR-0021).
- **lib/state.dart:** eşleşme, kitaplık (sohbet, klasör, proje, model), canlı bağlantı ve sohbet. Akış kopunca artan aralıklarla yeniden denenir.
- **lib/cache.dart, lib/outbox.dart:** kasadaki kopya ve gönderilmeyi bekleyen sorular (ADR-0023). Ekranlar önce kopyayı gösterir, sonra yenisini ister.
- **lib/talk.dart, lib/screens/talk.dart:** sesli sohbet; web'deki `endpointer.ts` ve `talk.ts` ile aynı kurallar. `TalkService.kt` ekran kapalıyken mikrofonu açık tutar.
- **lib/speaker.dart:** cevabı cümle cümle okuma.
- **lib/screens/:** `pair`, `home`, `chat_list`, `conversation`, `composer`; ayrı sayfalar `jobs`, `study`, `users`. Ortak alanlar, onay penceresi ve belge kaydetme `forms.dart` içinde.
- **lib/device.dart:** telefona özgü işler; karşılığı `DeviceChannel.kt`. Kasa `Vault.kt`, Android Keystore ile şifreli.
- **Ses (Kotlin):** `Audio.kt` mikrofon kaydı, WAV çalma ve ses dosyasını 16 kHz WAV'a çevirme (ADR-0024).
- **Arka plan (Kotlin):** `HubService` süren iş varken bekler, `CheckJob` 15 dakikada bir bakar, `Notifier` ikisinin ortak işidir ve kaldığı yeri kasada tutar (ADR-0022). `MainActivity.visible` iken bildirim gösterilmez.
- **assets/tr.json:** web dil dosyasının kopyası, test aynı kaldığını denetler. Uygulamaya özel metinler `tr_mobile.json` içinde.

Sınama: `flutter analyze && flutter test`. APK: `flutter build apk --release`.

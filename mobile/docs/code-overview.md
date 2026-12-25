# Mobil kodu

- **lib/api.dart:** istekler, hata kodları, eşleşme ve olay akışı. Yalnızca `https` adres kabul edilir (ADR-0021).
- **lib/state.dart:** eşleşme, kitaplık (sohbet, klasör, proje, model), canlı bağlantı ve sohbet. Akış kopunca artan aralıklarla yeniden denenir.
- **lib/screens/:** `pair`, `home`, `chat_list`, `conversation`, `composer`.
- **lib/device.dart:** telefona özgü işler; karşılığı `DeviceChannel.kt`. Kasa `Vault.kt`, Android Keystore ile şifreli.
- **assets/tr.json:** web dil dosyasının kopyası, test aynı kaldığını denetler. Uygulamaya özel metinler `tr_mobile.json` içinde.

Sınama: `flutter analyze && flutter test`. APK: `flutter build apk --release`.

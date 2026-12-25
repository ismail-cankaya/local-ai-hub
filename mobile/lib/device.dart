import 'package:flutter/services.dart';

class PickedFile {
  PickedFile(this.name, this.type, this.bytes);
  final String name, type;
  final Uint8List bytes;
  bool get isImage => type.startsWith('image/');
  bool get isAudio => type.startsWith('audio/'); // WAV'a çevrilmiş gelir; çevrilemediyse boştur
}

/// Telefona özgü işler; karşılığı `android/.../DeviceChannel.kt` içindedir.
class Device {
  static const _channel = MethodChannel('hub/device');

  /// Kasa Android Keystore ile şifrelenir. value null ise kayıt silinir.
  Future<String?> read(String key) => _channel.invokeMethod<String>('read', {'key': key});
  Future<void> write(String key, String? value) => _channel.invokeMethod('write', {'key': key, 'value': value});

  /// Kasadaki her şeyi siler.
  Future<void> wipe() => _channel.invokeMethod('wipe');
  Future<String> name() async => await _channel.invokeMethod<String>('name') ?? 'Android';

  Future<List<PickedFile>> pickFiles() async => _files(await _channel.invokeListMethod<Map<Object?, Object?>>('pick'));

  /// Görseller küçültülüp JPEG olarak gelir; konum bilgisi de böylece silinir.
  Future<List<PickedFile>> takePhoto() async => _files(await _channel.invokeListMethod<Map<Object?, Object?>>('photo'));

  /// Mikrofonu açar; izin verilmediyse ya da açılamadıysa false döner.
  Future<bool> record() async => await _channel.invokeMethod<bool>('record') ?? false;

  /// Kaydı bitirir ve WAV olarak verir.
  Future<Uint8List> recorded() async => (await _channel.invokeMethod<Uint8List>('recorded'))!;
  Future<void> discard() => _channel.invokeMethod('discard');

  /// WAV çalar. Sonuna kadar çalındıysa true; [silence] ya da başka bir uygulama kestiyse false.
  Future<bool> play(Uint8List wav) async => await _channel.invokeMethod<bool>('play', wav) ?? false;
  Future<void> silence() => _channel.invokeMethod('silence');

  /// Süren cevabı arka planda beklemeye başlar; gerekirse bildirim izni ister.
  Future<void> watch() => _channel.invokeMethod('watch');

  /// Ekrana gelen sohbetin bildirimini kaldırır.
  Future<void> seen(String chatId) => _channel.invokeMethod('seen', {'chat': chatId});

  /// 15 dakikada bir denetim.
  Future<void> setBackground(bool on) => _channel.invokeMethod('background', {'on': on});

  /// Bildirimden gelen, henüz işlenmemiş istek; bir kez okunur.
  Future<Map<Object?, Object?>?> incoming() => _channel.invokeMapMethod('incoming');
  void onIncoming(void Function()? handler) => _channel.setMethodCallHandler(handler == null ? null : (_) async => handler());

  Future<void> openUrl(String url) => _channel.invokeMethod('open', {'url': url});

  static List<PickedFile> filesOf(Object? raw) => _files((raw as List?)?.cast<Map<Object?, Object?>>());

  static List<PickedFile> _files(List<Map<Object?, Object?>>? raw) => [
    for (final f in raw ?? const <Map<Object?, Object?>>[]) PickedFile(f['name']! as String, f['type']! as String, f['bytes']! as Uint8List),
  ];
}

import 'package:flutter/services.dart';

class PickedFile {
  PickedFile(this.name, this.type, this.bytes);
  final String name, type;
  final Uint8List bytes;
  bool get isImage => type.startsWith('image/');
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

  Future<void> openUrl(String url) => _channel.invokeMethod('open', {'url': url});

  static List<PickedFile> _files(List<Map<Object?, Object?>>? raw) => [
    for (final f in raw ?? const <Map<Object?, Object?>>[]) PickedFile(f['name']! as String, f['type']! as String, f['bytes']! as Uint8List),
  ];
}

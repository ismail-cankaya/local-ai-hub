import 'dart:convert';

import 'api.dart';
import 'device.dart';
import 'models.dart';

/// Son okunanların kasadaki kopyası; bağlantı yokken ekranlar buradan açılır (ADR-0023).
class Cache {
  Cache(this._device, this._paired);
  final Device _device;
  final bool Function() _paired; // eşleşme kalktıktan sonra gelen cevap kasaya yazılmaz
  final _written = <String, int>{};

  static const recent = 20; // açılmasa da indirilen sohbet
  static const most = 50; // kopyası tutulan sohbet

  static String _key(String path) => 'cache$path';

  Future<Json?> read(String path) async {
    final saved = await _device.read(_key(path));
    return saved == null ? null : jsonDecode(saved) as Json;
  }

  Future<void> write(String path, Json reply) async {
    final text = jsonEncode(reply);
    if (!_paired() || _written[path] == text.hashCode) return;
    _written[path] = text.hashCode;
    await _device.write(_key(path), text);
  }

  /// Son sohbetlerin eksik kopyalarını indirir, listeden çıkanların kopyasını siler.
  Future<void> sync(Api api, List<Chat> chats) async {
    final had = await read('chats') ?? const {};
    final keep = <String, dynamic>{};
    for (final (i, c) in chats.indexed) {
      if (i >= most) break;
      if (had[c.id] == c.updatedAt) {
        keep[c.id] = c.updatedAt;
      } else if (i < recent) {
        final reply = await api.get('/chats/${c.id}');
        await write('/chats/${c.id}', reply);
        // Süren cevap bitince yeniden indirilsin.
        keep[c.id] = messagesOf(reply).lastOrNull?.running ?? false ? 0 : c.updatedAt;
      } else if (had.containsKey(c.id)) {
        keep[c.id] = had[c.id];
      }
    }
    if (!_paired()) return;
    for (final id in had.keys.where((id) => !keep.containsKey(id))) {
      _written.remove('/chats/$id');
      await _device.write(_key('/chats/$id'), null);
    }
    await write('chats', keep);
  }
}

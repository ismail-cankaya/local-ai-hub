import 'dart:async';

import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import 'api.dart';
import 'state.dart';

/// Okunan cevabın kimliği; aynı anda tek cevap okunur.
final speakerProvider = NotifierProvider<Speaker, String?>(Speaker.new);

class Speaker extends Notifier<String?> {
  int _turn = 0;

  @override
  String? build() {
    ref.watch(apiProvider);
    ref.onDispose(() => _turn++);
    return null;
  }

  Future<void> stop() async {
    _turn++;
    state = null;
    await ref.read(deviceProvider).silence();
  }

  /// Yalnızca bu kimlik okunuyorsa susar.
  void leave(String id) {
    if (ref.mounted && state == id) unawaited(stop());
  }

  Future<bool> read(String chatId, String messageId, {void Function()? onStart}) =>
      play(messageId, (n) => ref.read(apiProvider).sound('/chats/$chatId/messages/$messageId/speech?n=$n'), onStart: onStart);

  /// Cümle cümle okur; biri okunurken sonraki hazırlanır. Kesilmeden bittiyse true döner.
  Future<bool> play(String id, Future<Uint8List?> Function(int n) load, {void Function()? onStart}) async {
    await stop();
    final device = ref.read(deviceProvider), turn = _turn;
    state = id;
    try {
      var next = load(0);
      for (var n = 1; ; n++) {
        final sound = await next;
        if (turn != _turn) return false;
        if (sound == null) return true;
        next = load(n)..ignore();
        if (n == 1) onStart?.call();
        if (!await device.play(sound) || turn != _turn) return false;
      }
    } on PlatformException {
      throw ApiException('playback_failed');
    } finally {
      if (turn == _turn && ref.mounted) state = null;
    }
  }
}

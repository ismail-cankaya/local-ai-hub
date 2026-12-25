import 'dart:async';
import 'dart:convert';
import 'dart:math';

import 'package:flutter_riverpod/flutter_riverpod.dart';

import 'api.dart';
import 'models.dart';
import 'state.dart';

/// Servisle aynı biçimde rastgele kimlik. Yinelenen istek bu sayede ikinci mesajı açmaz.
String newId() {
  const letters = 'ABCDEFGHIJKLMNOPQRSTUVWXYZ234567';
  final random = Random.secure();
  return [for (var i = 0; i < 26; i++) letters[random.nextInt(32)]].join();
}

/// Gönderilecek soru; yeni sohbetse önce sohbet açılır.
class Outgoing {
  const Outgoing({required this.chatId, required this.body, this.create, this.error});
  factory Outgoing.fromJson(Json j) => Outgoing(chatId: j['chatId'] as String, body: j['body'] as Json, create: j['create'] as Json?, error: j['error'] as String?);
  final String chatId;
  final Json body;
  final Json? create;
  final String? error; // servis reddetti; kendiliğinden yeniden denenmez

  String get id => body['id'] as String;
  String get text => body['content'] as String;
  Outgoing failed(String? code) => Outgoing(chatId: chatId, body: body, create: create, error: code);
  Json toJson() => {'chatId': chatId, 'body': body, 'create': ?create, 'error': ?error};

  Future<void> deliver(Api api) async {
    if (create != null) await api.post('/chats', create!);
    await api.post('/chats/$chatId/messages', body);
  }
}

bool unreachable(ApiException e) => e.code == 'network' || e.code == 'timeout';

/// Bağlantı yokken yazılan sorular. Kasada durur, bağlantı gelince yazıldığı sırayla gider.
final outboxProvider = NotifierProvider<OutboxNotifier, List<Outgoing>>(OutboxNotifier.new);

class OutboxNotifier extends Notifier<List<Outgoing>> {
  static const _key = 'outbox';
  bool _sending = false;
  Timer? _retry;
  late Future<void> _loaded;

  @override
  List<Outgoing> build() {
    ref.watch(apiProvider);
    ref.listen(liveProvider, (_, online) {
      if (online) unawaited(flush());
    });
    ref.onDispose(() => _retry?.cancel());
    _loaded = _load();
    return const [];
  }

  Future<void> _load() async {
    final saved = await ref.read(deviceProvider).read(_key);
    if (saved == null || !ref.mounted) return;
    state = [for (final o in jsonDecode(saved) as List) Outgoing.fromJson(o as Json), ...state];
    unawaited(Future.microtask(flush));
  }

  Future<void> _set(List<Outgoing> next) {
    state = next;
    return ref.read(deviceProvider).write(_key, next.isEmpty ? null : jsonEncode(next));
  }

  Future<void> add(Outgoing o) async {
    await _loaded;
    await _set([...state, o]);
  }

  Future<void> remove(String id) => _set([
    for (final o in state)
      if (o.id != id) o,
  ]);

  /// Reddedilen soruyu yeniden dener.
  Future<void> retry(String id) async {
    await _set([for (final o in state) o.id == id ? o.failed(null) : o]);
    await flush();
  }

  Future<void> flush() async {
    if (_sending || !ref.mounted) return;
    _sending = true;
    _retry?.cancel();
    final waiting = <String>{}; // önceki sorusu gitmeyen sohbetler
    try {
      for (final o in [...state]) {
        if (o.error != null || waiting.contains(o.chatId)) {
          waiting.add(o.chatId);
          continue;
        }
        if (!state.any((x) => x.id == o.id)) continue; // bu arada silindi
        try {
          await o.deliver(ref.read(apiProvider));
          if (!ref.mounted) return;
          await remove(o.id);
          ref.read(changedChatProvider.notifier).mark(o.chatId);
          unawaited(ref.read(libraryProvider.notifier).refresh().onError<ApiException>((_, _) {}));
        } on ApiException catch (e) {
          if (!ref.mounted) return;
          if (unreachable(e)) return; // bağlantı gelince baştan denenir
          waiting.add(o.chatId);
          if (e.code == 'chat_busy') {
            _retry = Timer(const Duration(seconds: 5), () => unawaited(flush()));
          } else {
            await _set([for (final x in state) x.id == o.id ? x.failed(e.code) : x]);
          }
        }
      }
    } finally {
      _sending = false;
    }
  }
}

import 'dart:async';
import 'dart:convert';
import 'dart:math';

import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:http/http.dart' as http;

import 'api.dart';
import 'device.dart';
import 'models.dart';

final deviceProvider = Provider((_) => Device());
final httpProvider = Provider<http.Client>((ref) {
  final client = http.Client();
  ref.onDispose(client.close);
  return client;
});

/// Eşleşilen bilgisayar; null: eşleşme yok.
final connectionProvider = AsyncNotifierProvider<ConnectionNotifier, Connection?>(ConnectionNotifier.new);

class ConnectionNotifier extends AsyncNotifier<Connection?> {
  static const _key = 'connection';

  @override
  Future<Connection?> build() async {
    final saved = await ref.read(deviceProvider).read(_key);
    return saved == null ? null : Connection.fromJson(jsonDecode(saved) as Json);
  }

  Future<void> pair(String address, String code) async {
    final parsed = parseAddress(address, allowLocal: kDebugMode);
    final device = ref.read(deviceProvider), client = ref.read(httpProvider);
    final digits = parsed.code ?? code.trim();
    // Deneme derlemesi kodsuz, bilgisayarın kendisi gibi bağlanabilir.
    final connection = digits.isEmpty && parsed.base.scheme == 'http' ? Connection(parsed.base, '') : await Api.pair(client, parsed.base, digits, await device.name());
    await device.write(_key, jsonEncode(connection));
    state = AsyncData(connection);
  }

  /// Eşleşme kalkınca telefonda hiçbir şey kalmaz.
  Future<void> forget() async {
    await ref.read(deviceProvider).wipe();
    state = const AsyncData(null);
  }
}

/// Yalnızca eşleşme varken okunur.
final apiProvider = Provider<Api>((ref) {
  final connection = ref.watch(connectionProvider).value;
  if (connection == null) throw StateError('eşleşme yok');
  return Api(connection, ref.watch(httpProvider), onUnpaired: () => unawaited(ref.read(connectionProvider.notifier).forget()));
});

final libraryProvider = NotifierProvider<LibraryNotifier, Library>(LibraryNotifier.new);

class LibraryNotifier extends Notifier<Library> {
  @override
  Library build() {
    ref.watch(apiProvider);
    return Library();
  }

  Future<void> refresh() async {
    final api = ref.read(apiProvider);
    String? engineError;
    final models = api.get('/models').then(chatModelsOf).onError<ApiException>((e, _) {
      engineError = e.code;
      return const [];
    });
    final results = await Future.wait([
      for (final path in ['/chats', '/folders', '/projects', '/assistants', '/collections', '/memories', '/web-search']) api.get(path),
    ]);
    final names = await models;
    if (!ref.mounted) return;
    state = Library(
      chats: chatsOf(results[0]),
      folders: namedOf(results[1], 'folders'),
      projects: namedOf(results[2], 'projects'),
      assistants: namedOf(results[3], 'assistants'),
      collections: namedOf(results[4], 'collections'),
      memories: memoriesOf(results[5]),
      canSearch: results[6]['ready'] == true,
      models: names,
      engineError: engineError,
    );
  }
}

/// Başka yerde değişen son sohbet ve sıra numarası.
final changedChatProvider = NotifierProvider<ChangedChat, (String, int)>(ChangedChat.new);

class ChangedChat extends Notifier<(String, int)> {
  @override
  (String, int) build() => ('', 0);
  void mark(String id) => state = (id, state.$2 + 1);
}

/// Bilgisayarla canlı bağlantı. true: olay akışı açık. Kopunca artan aralıklarla yeniden dener (ADR-0021).
final liveProvider = NotifierProvider<LiveNotifier, bool>(LiveNotifier.new);

class LiveNotifier extends Notifier<bool> {
  StreamSubscription<void>? _events;
  Timer? _retry, _soon;
  int _failures = 0;
  String? _last;
  bool _active = false;

  @override
  bool build() {
    ref.watch(apiProvider);
    _last = null;
    ref.onDispose(stop);
    return true;
  }

  void start() {
    if (_active) return;
    _active = true;
    _failures = 0;
    _connect();
  }

  void stop() {
    _active = false;
    _retry?.cancel();
    _soon?.cancel();
    unawaited(_events?.cancel());
    _events = null;
  }

  /// Ağ değişince ya da uygulama öne gelince beklemeden dener.
  void restart() {
    stop();
    start();
  }

  void _connect() {
    unawaited(_events?.cancel());
    var opened = false;
    void open() {
      if (opened) return;
      opened = true;
      _failures = 0;
      state = true;
    }

    unawaited(_refresh(open));
    _events = ref
        .read(apiProvider)
        .events('/events', lastId: _last)
        .listen(
          (e) {
            open();
            if (e.id.isNotEmpty) _last = e.id;
            if (e.name == 'change') _changed(e.data['id'] as String? ?? '');
          },
          onError: (_) => _lost(),
          onDone: _lost,
          cancelOnError: true,
        );
  }

  Future<void> _refresh(void Function() open) async {
    try {
      await ref.read(libraryProvider.notifier).refresh();
      if (_active && ref.mounted) open();
    } on ApiException {
      // Bağlantıyı olay akışının hatası yönetir.
    }
  }

  void _lost() {
    if (!_active || !ref.mounted) return;
    state = false;
    _retry?.cancel();
    _retry = Timer(Duration(milliseconds: 500 * pow(2, min(_failures++, 5)).toInt()), _connect);
  }

  void _changed(String chatId) {
    if (chatId.isNotEmpty) ref.read(changedChatProvider.notifier).mark(chatId);
    _soon?.cancel();
    _soon = Timer(const Duration(milliseconds: 150), () => unawaited(_refresh(() {})));
  }
}

class Conversation {
  const Conversation({this.messages, this.error, this.version = 0});
  final List<Message>? messages;
  final String? error;
  final int version; // akan metin aynı nesnede büyür, ekran bununla yenilenir

  String? get runId => messages?.lastOrNull?.running ?? false ? messages!.last.runId : null;
}

final conversationProvider = NotifierProvider.autoDispose.family<ConversationNotifier, Conversation, String>(ConversationNotifier.new);

class ConversationNotifier extends Notifier<Conversation> {
  ConversationNotifier(this.chatId);
  final String chatId;
  StreamSubscription<void>? _run;
  String? _following;
  Timer? _retry;

  @override
  Conversation build() {
    ref.watch(apiProvider);
    // Bağlantı geri gelince sohbet de tazelenir.
    ref.listen(liveProvider, (before, now) {
      if (now && before == false) unawaited(reload());
    });
    ref.listen(changedChatProvider, (_, now) {
      if (now.$1 == chatId) unawaited(reload());
    });
    ref.onDispose(_unfollow);
    Future.microtask(reload);
    return const Conversation();
  }

  Future<void> reload() async {
    if (!ref.mounted) return;
    try {
      final messages = messagesOf(await ref.read(apiProvider).get('/chats/$chatId'));
      if (!ref.mounted) return;
      final last = messages.lastOrNull, old = state.messages?.lastOrNull;
      // Akan cevabın elimizdeki metni kayıttakinden yenidir.
      if (last != null && old != null && last.running && last.id == old.id && old.content.length > last.content.length) last.content = old.content;
      state = Conversation(messages: messages, version: state.version + 1);
      _follow(last);
      unawaited(ref.read(deviceProvider).seen(chatId));
    } on ApiException catch (e) {
      if (ref.mounted && state.messages == null) state = Conversation(error: e.code);
    }
  }

  void _unfollow() {
    _following = null;
    _retry?.cancel();
    unawaited(_run?.cancel());
    _run = null;
  }

  void _follow(Message? m) {
    final runId = m != null && m.running ? m.runId : null;
    if (runId == null) return _unfollow();
    if (_following == runId) return;
    _unfollow();
    _following = runId;
    _listen(runId);
  }

  void _listen(String runId) {
    unawaited(ref.read(deviceProvider).watch());
    void change(void Function(Message) edit) {
      final m = state.messages?.lastOrNull;
      if (!ref.mounted || m?.runId != runId) return;
      edit(m!);
      state = Conversation(messages: state.messages, version: state.version + 1);
    }

    void read(Message m, Json d) {
      m.queued = d['queued'] as bool? ?? false;
      m.searchQuery = d['searchQuery'] as String? ?? '';
      m.readingDone = (d['reading'] as Map?)?['done'] as int? ?? 0;
      m.readingTotal = (d['reading'] as Map?)?['total'] as int? ?? 0;
      if (d['sources'] != null) m.sources = [for (final s in d['sources'] as List) Source((s as Map).cast<String, dynamic>())];
    }

    void lost() {
      if (_following != runId || !ref.mounted) return;
      _retry = Timer(const Duration(seconds: 2), () {
        _following = null;
        unawaited(
          reload().then((_) {
            // Okunamadıysa yeniden denenir; okunduysa reload akışı zaten açmıştır.
            if (ref.mounted && _following == null && state.runId == runId) {
              _following = runId;
              lost();
            }
          }),
        );
      });
    }

    _run = ref
        .read(apiProvider)
        .events('/runs/$runId/stream')
        .listen(
          (e) {
            switch (e.name) {
              case 'snapshot': // her bağlantı metnin tamamıyla başlar
                change((m) {
                  read(m, e.data);
                  m.content = e.data['content'] as String? ?? '';
                });
              case 'state':
                change((m) => read(m, e.data));
              case 'delta':
                change((m) => m.content += e.data['text'] as String);
              case 'done':
                change((m) {
                  m.status = e.data['status'] as String;
                  m.errorCode = e.data['errorCode'] as String?;
                });
                _unfollow();
                unawaited(reload());
                unawaited(ref.read(libraryProvider.notifier).refresh().onError<ApiException>((_, _) {}));
            }
          },
          onError: (_) => lost(),
          onDone: lost,
          cancelOnError: true,
        );
  }
}

/// İş yokken 15 dakikada bir bildirim denetimi; kapatılmadıkça açıktır.
final backgroundProvider = AsyncNotifierProvider<BackgroundNotifier, bool>(BackgroundNotifier.new);

class BackgroundNotifier extends AsyncNotifier<bool> {
  @override
  Future<bool> build() async {
    final device = ref.read(deviceProvider);
    final on = await device.read('background') != 'off';
    await device.setBackground(on);
    return on;
  }

  Future<void> set(bool on) async {
    state = AsyncData(on);
    final device = ref.read(deviceProvider);
    await device.write('background', on ? null : 'off');
    await device.setBackground(on);
  }
}

/// Paylaşımdan ya da ana ekrandan gelen, soruya dönüşmeyi bekleyen içerik.
class Draft {
  const Draft({this.text = '', this.files = const [], this.camera = false});
  final String text;
  final List<PickedFile> files;
  final bool camera;
}

final draftProvider = NotifierProvider<DraftNotifier, Draft?>(DraftNotifier.new);

class DraftNotifier extends Notifier<Draft?> {
  @override
  Draft? build() => null;
  void set(Draft? draft) => state = draft;
}

/// Yeni sohbetin seçimleri ve seçili model.
class Choices {
  const Choices({this.model = '', this.assistantId = '', this.projectId = '', this.collectionId = '', this.memoryOff = false});
  final String model, assistantId, projectId, collectionId;
  final bool memoryOff;
  Choices copyWith({String? model, String? assistantId, String? projectId, String? collectionId, bool? memoryOff}) => Choices(
    model: model ?? this.model,
    assistantId: assistantId ?? this.assistantId,
    projectId: projectId ?? this.projectId,
    collectionId: collectionId ?? this.collectionId,
    memoryOff: memoryOff ?? this.memoryOff,
  );
}

final choicesProvider = NotifierProvider<ChoicesNotifier, Choices>(ChoicesNotifier.new);

class ChoicesNotifier extends Notifier<Choices> {
  @override
  Choices build() {
    unawaited(
      ref.read(deviceProvider).read('model').then((saved) {
        if (saved != null && ref.mounted && state.model.isEmpty) state = state.copyWith(model: saved);
      }),
    );
    return const Choices();
  }

  void set(Choices next) {
    if (next.model != state.model) unawaited(ref.read(deviceProvider).write('model', next.model));
    state = next;
  }

  /// Kurulu değilse ilk kurulu modele düşer.
  String modelFor(Library library) => library.models.contains(state.model) ? state.model : library.models.firstOrNull ?? '';
}

/// Soruyu gönderir; sohbet yoksa seçimlerle açar. Sohbetin kimliğini döner.
Future<String> sendQuestion(WidgetRef ref, String? chatId, String text, {List<String> images = const [], List<String> files = const [], bool web = false, String? editOf}) async {
  final api = ref.read(apiProvider), library = ref.read(libraryProvider), choices = ref.read(choicesProvider);
  var model = ref.read(choicesProvider.notifier).modelFor(library);
  if (chatId == null) {
    String modelOf(List<Named> list, String id) => list.where((x) => x.id == id && library.models.contains(x.model)).firstOrNull?.model ?? '';
    for (final own in [modelOf(library.projects, choices.projectId), modelOf(library.assistants, choices.assistantId)]) {
      if (own.isNotEmpty) model = own;
    }
  }
  final id =
      chatId ??
      ((await api.post('/chats', {
                'model': model,
                if (choices.assistantId.isNotEmpty) 'assistantId': choices.assistantId,
                if (choices.projectId.isNotEmpty) 'projectId': choices.projectId,
                if (choices.collectionId.isNotEmpty) 'collectionId': choices.collectionId,
                if (choices.memoryOff) 'memoryOff': true,
              }))['chat']
              as Map)['id']
          as String;
  await api.post('/chats/$id/messages', {'content': text, 'model': model, if (images.isNotEmpty) 'images': images, if (files.isNotEmpty) 'files': files, if (web) 'web': true, 'editOf': ?editOf});
  return id;
}

import 'dart:async';
import 'dart:convert';
import 'dart:math';

import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_riverpod/misc.dart';
import 'package:http/http.dart' as http;

import 'api.dart';
import 'cache.dart';
import 'device.dart';
import 'models.dart';
import 'outbox.dart';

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
    state = const AsyncData(null); // önce: yoldaki cevaplar silinen kasaya yazılmasın
    await ref.read(deviceProvider).wipe();
  }
}

/// Yalnızca eşleşme varken okunur.
final apiProvider = Provider<Api>((ref) {
  final connection = ref.watch(connectionProvider).value;
  if (connection == null) throw StateError('eşleşme yok');
  return Api(connection, ref.watch(httpProvider), onUnpaired: () => unawaited(ref.read(connectionProvider.notifier).forget()));
});

final cacheProvider = Provider<Cache>((ref) {
  final connection = ref.watch(connectionProvider).value;
  return Cache(ref.read(deviceProvider), () => connection != null && ref.mounted && identical(ref.read(connectionProvider).value, connection));
});

final libraryProvider = NotifierProvider<LibraryNotifier, Library>(LibraryNotifier.new);

class LibraryNotifier extends Notifier<Library> {
  @override
  Library build() {
    ref.watch(apiProvider);
    _fresh = false;
    Future.microtask(_openSaved);
    return Library();
  }

  static const _paths = ['/chats', '/folders', '/projects', '/assistants', '/collections', '/memories', '/web-search', '/speech', '/voice', '/tools', '/skills', '/session'];
  bool _fresh = false, _syncing = false;
  int _asked = 0, _shown = 0;

  Library _library(List<Json> r, Json models, String? engineError) => Library(
    chats: chatsOf(r[0]),
    folders: namedOf(r[1], 'folders'),
    projects: namedOf(r[2], 'projects'),
    assistants: namedOf(r[3], 'assistants'),
    collections: namedOf(r[4], 'collections'),
    memories: memoriesOf(r[5]),
    canSearch: r[6]['ready'] == true,
    canDictate: r[7]['ready'] == true,
    canSpeak: r[8]['ready'] == true,
    models: chatModelsOf(models),
    toolModels: r[9]['limited'] == true ? const [] : chatModelsOf(models, tools: true),
    limited: r[9]['limited'] == true,
    toolScores: toolScoresOf(r[9]),
    skills: namedOf(r[10], 'skills'),
    owner: (r[11]['user'] as Map?)?['role'] == 'owner',
    engineError: engineError,
  );

  /// Bağlantı kurulana dek son görülen liste.
  Future<void> _openSaved() async {
    if (!ref.mounted) return;
    final cache = ref.read(cacheProvider);
    final saved = await Future.wait([
      for (final path in [..._paths, '/models']) cache.read(path),
    ]);
    if (!ref.mounted || _fresh || saved.first == null) return;
    state = _library([for (final j in saved.take(_paths.length)) j ?? const {}], saved.last ?? const {}, null);
  }

  Future<void> refresh() async {
    final api = ref.read(apiProvider), cache = ref.read(cacheProvider);
    final turn = ++_asked;
    String? engineError;
    final models = api.get('/models').then<Json?>((j) => j).onError<ApiException>((e, _) {
      engineError = e.code;
      return null;
    });
    final replies = await Future.wait([
      for (final path in _paths)
        // Misafire kapalı alan boş görünür (ADR-0035).
        api.get(path).onError<ApiException>((e, _) => e.code == 'not_allowed' ? {'limited': true} : throw e),
    ]);
    final reply = await models;
    if (!ref.mounted || turn < _shown) return; // daha yeni bir istek önce döndü
    _shown = turn;
    _fresh = true;
    state = _library(replies, reply ?? const {}, engineError);
    for (final (i, path) in _paths.indexed) {
      unawaited(cache.write(path, replies[i]));
    }
    if (reply != null) unawaited(cache.write('/models', reply));
    unawaited(_sync(cache, api));
  }

  Future<void> _sync(Cache cache, Api api) async {
    if (_syncing) return;
    _syncing = true;
    try {
      await cache.sync(api, state.chats);
    } on ApiException {
      // Kopya bir sonraki yenilemede tamamlanır.
    } finally {
      _syncing = false;
    }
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
  const Conversation({this.messages, this.job, this.error, this.version = 0});
  final List<Message>? messages;
  final Job? job;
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
    Future.microtask(_openSaved);
    return const Conversation();
  }

  Future<void> _openSaved() async {
    if (!ref.mounted) return;
    final saved = await ref.read(cacheProvider).read('/chats/$chatId');
    if (!ref.mounted) return;
    if (saved != null && state.messages == null) state = Conversation(messages: messagesOf(saved), job: jobOf(saved));
    await reload();
  }

  Future<void> reload() async {
    if (!ref.mounted) return;
    try {
      final reply = await ref.read(apiProvider).get('/chats/$chatId');
      if (!ref.mounted) return;
      final messages = messagesOf(reply);
      if (!(messages.lastOrNull?.running ?? false)) unawaited(ref.read(cacheProvider).write('/chats/$chatId', reply));
      final last = messages.lastOrNull, old = state.messages?.lastOrNull;
      // Akan cevabın elimizdeki metni kayıttakinden yenidir.
      if (last != null && old != null && last.running && last.id == old.id && old.content.length > last.content.length) last.content = old.content;
      state = Conversation(messages: messages, job: jobOf(reply), version: state.version + 1);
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
      state = Conversation(messages: state.messages, job: state.job, version: state.version + 1);
    }

    void read(Message m, Json d) {
      m.queued = d['queued'] as bool? ?? false;
      m.searchQuery = d['searchQuery'] as String? ?? '';
      m.readingDone = (d['reading'] as Map?)?['done'] as int? ?? 0;
      m.readingTotal = (d['reading'] as Map?)?['total'] as int? ?? 0;
      if (d['calls'] != null) m.calls = callsOf(d);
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

typedef Read = T Function<T>(ProviderListenable<T>);

/// Soruyu gönderir; sohbet yoksa seçimlerle açar. Bağlantı yoksa sıraya koyar; sesli soru sıraya girmez, hata verir. Sohbetin kimliğini döner.
Future<String> sendQuestion(
  Read read,
  String? chatId,
  String text, {
  List<String> images = const [],
  List<String> files = const [],
  bool web = false,
  bool tools = false,
  bool spoken = false,
  String skill = '',
  String? editOf,
}) async {
  final api = read(apiProvider), library = read(libraryProvider), choices = read(choicesProvider), outbox = read(outboxProvider.notifier);
  final online = read(liveProvider), behind = read(outboxProvider).any((o) => o.chatId == chatId);
  var model = read(choicesProvider.notifier).modelFor(library);
  if (chatId == null) {
    String modelOf(List<Named> list, String id) => list.where((x) => x.id == id && library.models.contains(x.model)).firstOrNull?.model ?? '';
    for (final own in [modelOf(library.projects, choices.projectId), modelOf(library.assistants, choices.assistantId)]) {
      if (own.isNotEmpty) model = own;
    }
  }
  final id = chatId ?? newId();
  final question = Outgoing(
    chatId: id,
    create: chatId != null
        ? null
        : {
            'id': id,
            'model': model,
            if (choices.assistantId.isNotEmpty) 'assistantId': choices.assistantId,
            if (choices.projectId.isNotEmpty) 'projectId': choices.projectId,
            if (choices.collectionId.isNotEmpty) 'collectionId': choices.collectionId,
            if (choices.memoryOff) 'memoryOff': true,
          },
    body: {
      'id': newId(),
      'content': text,
      'model': model,
      if (images.isNotEmpty) 'images': images,
      if (files.isNotEmpty) 'files': files,
      if (web) 'web': true,
      if (tools) 'tools': true,
      if (spoken) 'spoken': true,
      if (skill.isNotEmpty) 'skill': skill,
      'editOf': ?editOf,
    },
  );
  if (editOf == null && !spoken && (!online || behind)) {
    await outbox.add(question);
    return id;
  }
  try {
    await question.deliver(api);
  } on ApiException catch (e) {
    // İstek ulaşmış, cevabı kaybolmuş olabilir; aynı kimlikle yinelenince ikinci mesaj açılmaz.
    if (editOf != null || spoken || !unreachable(e)) rethrow;
    await outbox.add(question);
  }
  return id;
}

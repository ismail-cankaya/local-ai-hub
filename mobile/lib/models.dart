typedef Json = Map<String, dynamic>;

List<T> _list<T>(Object? raw, T Function(Json) make) => [for (final x in (raw as List? ?? const [])) make((x as Map).cast<String, dynamic>())];

class Chat {
  Chat(Json j)
    : id = j['id'] as String,
      title = j['title'] as String? ?? '',
      updatedAt = j['updatedAt'] as int? ?? 0,
      pinned = j['pinned'] as bool? ?? false,
      folderId = j['folderId'] as String?,
      projectId = j['projectId'] as String?,
      memoryOff = j['memoryOff'] as bool? ?? false;
  final String id, title;
  final int updatedAt;
  final bool pinned, memoryOff;
  final String? folderId, projectId;
}

/// Adı olan bir seçenek: klasör, proje, asistan ya da havuz.
class Named {
  Named(Json j) : id = j['id'] as String, name = j['name'] as String, model = j['model'] as String? ?? '';
  final String id, name, model;
}

class Attachment {
  Attachment(Json j, {required this.isImage}) : id = j['id'] as String, name = j['name'] as String? ?? '';
  final String id, name;
  final bool isImage;
}

class Source {
  Source(Json j) : n = j['n'] as int, name = j['name'] as String, label = j['label'] as String, text = j['text'] as String, url = j['url'] as String? ?? '';
  final int n;
  final String name, label, text, url;
}

class Message {
  Message(Json j)
    : id = j['id'] as String,
      role = j['role'] as String,
      content = j['content'] as String? ?? '',
      status = j['status'] as String? ?? 'complete',
      errorCode = j['errorCode'] as String?,
      runId = j['runId'] as String?,
      model = j['model'] as String? ?? '',
      siblings = (j['siblings'] as List? ?? const []).cast<String>(),
      images = _list(j['images'], (x) => Attachment(x, isImage: true)),
      files = _list(j['files'], (x) => Attachment(x, isImage: false)),
      sources = _list(j['sources'], Source.new),
      searchQuery = j['searchQuery'] as String? ?? '';

  final String id, role, model;
  final List<String> siblings;
  final List<Attachment> images, files;
  final String? runId;
  // Cevap akarken değişir; ekran her değişiklikte yeniden çizilir.
  String content, status, searchQuery;
  String? errorCode;
  List<Source> sources;
  bool queued = false;
  int readingDone = 0, readingTotal = 0;

  bool get running => status == 'running';
}

class Memory {
  Memory(Json j) : id = j['id'] as String, text = j['text'] as String, suggested = j['suggested'] as bool? ?? false;
  final String id, text;
  final bool suggested;
}

class Library {
  Library({
    this.chats = const [],
    this.folders = const [],
    this.projects = const [],
    this.assistants = const [],
    this.collections = const [],
    this.models = const [],
    this.memories = const [],
    this.canSearch = false,
    this.canDictate = false,
    this.canSpeak = false,
    this.engineError,
  });
  final List<Chat> chats;
  final List<Named> folders, projects, assistants, collections;
  final List<String> models;
  final List<Memory> memories;
  final bool canSearch, canDictate, canSpeak;
  final String? engineError;
}

List<Chat> chatsOf(Json j) => _list(j['chats'], Chat.new);
List<Named> namedOf(Json j, String key) => _list(j[key], Named.new);
List<Memory> memoriesOf(Json j) => _list(j['memories'], Memory.new);
List<Message> messagesOf(Json j) => _list(j['messages'], Message.new);
List<String> chatModelsOf(Json j) => [
  for (final m in (j['models'] as List? ?? const []))
    if ((m as Map)['embedding'] != true) m['name'] as String,
];

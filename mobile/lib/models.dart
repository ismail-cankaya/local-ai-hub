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

class ToolCall {
  ToolCall(Json j)
    : id = j['id'] as String,
      name = j['name'] as String,
      level = j['level'] as String,
      status = j['status'] as String,
      result = j['result'] as String? ?? '',
      arguments = (j['arguments'] as Map? ?? const {}).cast<String, dynamic>(),
      canRemember = j['canRemember'] as bool? ?? false,
      // Yalnızca resimler gösterilir; SVG'yi Flutter çizemez.
      pictures = [
        for (final f in j['files'] as List? ?? const [])
          if ((f as Map)['mime'] != 'image/svg+xml' && (f['mime'] as String).startsWith('image/')) (id: f['id'] as String, name: f['name'] as String),
      ];
  final String id, name, level, status, result;
  final List<({String id, String name})> pictures;
  final Json arguments;
  final bool canRemember;
}

/// Arka plan görevinin durumu.
class Job {
  Job(Json j)
    : id = j['id'] as String,
      chatId = j['chatId'] as String? ?? '',
      goal = j['goal'] as String? ?? '',
      status = j['status'] as String,
      reason = j['reason'] as String? ?? '',
      limitMinutes = j['limitMinutes'] as int? ?? 0,
      limitCalls = j['limitCalls'] as int? ?? 0,
      spentMs = j['spentMs'] as int? ?? 0,
      calls = j['calls'] as int? ?? 0,
      dueAt = j['dueAt'] as int?,
      research = j['kind'] == 'research',
      artifactId = j['artifactId'] as String?,
      createdAt = j['createdAt'] as int? ?? 0,
      checked = (j['review'] as Map?)?['checked'] as int?,
      weak = ((j['review'] as Map?)?['weak'] as List? ?? const []).cast<String>(),
      steps = [for (final s in j['steps'] as List? ?? const []) (title: (s as Map)['title'] as String, status: s['status'] as String)];
  final String id, chatId, goal, status, reason;
  final int limitMinutes, limitCalls, spentMs, calls, createdAt;
  final int? checked, dueAt;
  final bool research;
  final String? artifactId;
  final List<String> weak;
  final List<({String title, String status})> steps;

  bool get stopped => status == 'paused' || status == 'failed';
  bool get over => status == 'complete' || status == 'cancelled';
}

Job? jobOf(Json j) => j['job'] == null ? null : Job((j['job'] as Map).cast<String, dynamic>());

/// Zamanı ya da dosyası gelince çalışan kurulu görev.
class Schedule {
  Schedule(Json j)
    : id = j['id'] as String,
      kind = j['kind'] as String,
      goal = j['goal'] as String,
      folder = j['folder'] as String? ?? '',
      note = j['note'] as String? ?? '',
      minute = j['minute'] as int? ?? 0,
      weekdays = j['weekdays'] as int? ?? 0,
      nextAt = j['nextAt'] as int? ?? 0,
      enabled = j['enabled'] as bool,
      model = j['model'] as String? ?? '',
      minutes = j['minutes'] as int? ?? 30,
      calls = j['calls'] as int? ?? 30,
      allowWeb = j['allowWeb'] as bool? ?? false,
      lastChatId = j['lastChatId'] as String?;
  final String id, kind, goal, folder, note, model;
  final int minute, weekdays, nextAt, minutes, calls; // weekdays: bit 0 pazar
  final bool enabled, allowWeb;
  final String? lastChatId;
}

/// Ders notundan hazırlanan set.
class Study {
  Study(Json j)
    : id = j['id'] as String,
      fileId = j['fileId'] as String,
      fileName = j['fileName'] as String,
      kind = j['kind'] as String,
      status = j['status'] as String,
      errorCode = j['errorCode'] as String? ?? 'unknown',
      wanted = j['wanted'] as int? ?? 0,
      count = j['count'] as int? ?? 0,
      due = j['due'] as int? ?? 0,
      dropped = j['dropped'] as int? ?? 0;
  final String id, fileId, fileName, kind, status, errorCode;
  final int wanted, count, due, dropped;
  bool get running => status == 'running';
}

class StudyItem {
  StudyItem(Json j)
    : n = j['n'] as int,
      part = j['part'] as int? ?? 0,
      dueAt = j['dueAt'] as int? ?? 0,
      question = j['question'] as String? ?? '',
      answer = j['answer'] as String,
      label = j['label'] as String? ?? '',
      quote = j['quote'] as String? ?? '',
      options = (j['options'] as List? ?? const []).cast<String>();
  final int n, part, dueAt;
  final String question, answer, label, quote;
  final List<String> options;
}

/// Asistanı kullanan kişi.
class Person {
  Person(Json j)
    : id = j['id'] as String,
      name = j['name'] as String,
      role = j['role'] as String,
      models = (j['models'] as List? ?? const []).cast<String>(),
      dailyLimit = j['dailyLimit'] as int? ?? 0,
      usedToday = j['usedToday'] as int? ?? 0,
      expiresAt = j['expiresAt'] as int? ?? 0;
  final String id, name, role;
  final List<String> models;
  final int dailyLimit, usedToday, expiresAt; // expiresAt 0: süresiz
  bool get closed => expiresAt > 0 && expiresAt <= DateTime.now().millisecondsSinceEpoch;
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
      searchQuery = j['searchQuery'] as String? ?? '',
      tools = j['tools'] as bool? ?? false,
      calls = _list(j['calls'], ToolCall.new),
      flagged = _list(j['flagged'], (x) => (place: [x['name'], x['label']].where((s) => s != '').join(', '), text: x['text'] as String));

  final String id, role, model;
  final List<({String place, String text})> flagged; // belgede asistana yazıldığı için modele verilmeyenler
  final List<String> siblings;
  final List<Attachment> images, files;
  final String? runId;
  // Cevap akarken değişir; ekran her değişiklikte yeniden çizilir.
  String content, status, searchQuery;
  String? errorCode;
  List<Source> sources;
  List<ToolCall> calls;
  final bool tools; // soruda araçlar açıktı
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
    this.skills = const [],
    this.models = const [],
    this.toolModels = const [],
    this.toolScores = const {},
    this.memories = const [],
    this.limited = false,
    this.owner = false,
    this.canSearch = false,
    this.canDictate = false,
    this.canSpeak = false,
    this.engineError,
  });
  final List<Chat> chats;
  final List<Named> folders, projects, assistants, collections, skills;
  final List<String> models;
  final List<String> toolModels; // araç çağırabilenler
  final Map<String, (int, int)> toolScores; // araç sınamasında doğru ve toplam
  final List<Memory> memories;
  final bool limited; // misafir: web ve araç yok
  final bool owner; // bilgisayarın sahibinin telefonu
  final bool canSearch, canDictate, canSpeak;
  final String? engineError;
}

List<Chat> chatsOf(Json j) => _list(j['chats'], Chat.new);
List<Named> namedOf(Json j, String key) => _list(j[key], Named.new);
List<Memory> memoriesOf(Json j) => _list(j['memories'], Memory.new);
List<Job> jobsOf(Json j) => _list(j['jobs'], Job.new);
List<Schedule> schedulesOf(Json j) => _list(j['schedules'], Schedule.new);
List<Study> studiesOf(Json j) => _list(j['studies'], Study.new);
List<StudyItem> studyItemsOf(Json j) => _list(j['items'], StudyItem.new);
List<Person> peopleOf(Json j) => _list(j['users'], Person.new);
List<Message> messagesOf(Json j) => _list(j['messages'], Message.new);
List<ToolCall> callsOf(Json j) => _list(j['calls'], ToolCall.new);
Map<String, (int, int)> toolScoresOf(Json j) => {for (final s in (j['scores'] as List? ?? const [])) (s as Map)['model'] as String: (s['passed'] as int, s['total'] as int)};
List<String> chatModelsOf(Json j, {bool tools = false}) => [
  for (final m in (j['models'] as List? ?? const []))
    if ((m as Map)['embedding'] != true && (!tools || m['tools'] == true)) m['name'] as String,
];

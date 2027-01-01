import 'dart:async';
import 'dart:convert';
import 'dart:io';
import 'dart:math';
import 'dart:typed_data';

import 'package:flutter/services.dart';
import 'package:flutter/widgets.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:local_ai_hub/app.dart';
import 'package:local_ai_hub/device.dart';
import 'package:local_ai_hub/state.dart';
import 'package:local_ai_hub/strings.dart';

class FakeDevice extends Device {
  int installs = 0;
  bool canInstall = true;
  @override
  Future<String> version() async => '6.3.0';
  @override
  Future<void> installApp() async => canInstall ? installs++ : throw PlatformException(code: 'device');

  final saves = <String>[];
  bool canSave = true;
  @override
  Future<bool> save(String name, String type, Uint8List bytes) async {
    if (!canSave) throw PlatformException(code: 'device');
    saves.add('$name $type ${utf8.decode(bytes)}');
    return true;
  }

  final vault = <String, String>{};
  List<PickedFile> files = [];
  final opened = <String>[];
  int watched = 0;
  final seenChats = <String>[];
  bool? background;
  Map<Object?, Object?>? waiting;
  void Function()? _handler;

  /// Bildirime dokunulmuş gibi davranır.
  void arrive(Map<Object?, Object?> request) {
    waiting = request;
    _handler?.call();
  }

  @override
  Future<void> seen(String chatId) async => seenChats.add(chatId);
  @override
  Future<void> watch() async => watched++;
  @override
  Future<void> setBackground(bool on) async => background = on;
  @override
  Future<Map<Object?, Object?>?> incoming() async {
    final request = waiting;
    waiting = null;
    return request;
  }

  @override
  void onIncoming(void Function()? handler) => _handler = handler;
  @override
  Future<String?> read(String key) async => vault[key];
  @override
  Future<void> write(String key, String? value) async => value == null ? vault.remove(key) : vault[key] = value;
  @override
  Future<void> wipe() async => vault.clear();
  @override
  Future<String> name() async => 'A34';
  @override
  Future<List<PickedFile>> pickFiles() async => files;
  @override
  Future<List<PickedFile>> takePhoto() async => files;
  final played = <String>[];
  Completer<bool>? playing;
  @override
  Future<bool> play(Uint8List wav) {
    played.add(utf8.decode(wav));
    return (playing = Completer<bool>()).future;
  }

  @override
  Future<void> silence() async {
    if (playing?.isCompleted ?? true) return;
    playing!.complete(false);
  }

  void Function(Uint8List)? sound;
  final holds = <bool>[];
  @override
  Future<bool> listen(void Function(Uint8List) onSound, {required void Function() onStop}) async {
    sound = onSound;
    return microphone;
  }

  @override
  Future<void> deafen() async => sound = null;
  @override
  Future<void> hold(bool on) async => holds.add(on);

  /// Mikrofona [ms] boyunca [level] yüksekliğinde ses verir.
  void hear(double level, int ms) {
    for (var i = 0; i < ms ~/ 100; i++) {
      final pcm = Int16List(1600);
      for (var j = 0; j < pcm.length; j++) {
        pcm[j] = (level * 32767 * sin(j / 3)).round();
      }
      sound?.call(pcm.buffer.asUint8List());
    }
  }

  bool microphone = true;
  int discarded = 0;
  @override
  Future<bool> record() async => microphone;
  @override
  Future<Uint8List> recorded() async => Uint8List.fromList([82, 73, 70, 70]);
  @override
  Future<void> discard() async => discarded++;
  @override
  Future<void> openUrl(String url) async => opened.add(url);
}

class _Bundle extends CachingAssetBundle {
  @override
  Future<ByteData> load(String key) async => ByteData.sublistView(File(key).readAsBytesSync());
  @override
  Future<String> loadString(String key, {bool cache = true}) async => File(key).readAsStringSync();
}

/// Servisin sözleşmesini bellekte uygular.
class FakeServer extends http.BaseClient {
  bool guest = false, owner = false;
  final skills = <Map<String, dynamic>>[],
      schedules = <Map<String, dynamic>>[],
      jobs = <Map<String, dynamic>>[],
      users = <Map<String, dynamic>>[],
      studies = <Map<String, dynamic>>[],
      items = <Map<String, dynamic>>[];
  Map<String, dynamic> update = {'version': '6.3.0', 'enabled': true, 'checked': false, 'phase': '', 'done': 0, 'total': 0};
  String app = '';
  bool canDictate = false;
  List<String> sentences = [];
  String heard = '';
  bool down = false, loseReplies = false;
  String newest = ''; // son açılan sohbet
  final calls = <String>[];
  final bodies = <Map<String, dynamic>>[];
  final chats = <Map<String, dynamic>>[];
  final messages = <String, List<Map<String, dynamic>>>{};
  final folders = <Map<String, dynamic>>[], projects = <Map<String, dynamic>>[], memories = <Map<String, dynamic>>[];
  Map<String, dynamic>? job;
  List<String> models = ['qwen2.5:7b'];
  bool canSearch = false;
  final streams = <String, StreamController<List<int>>>{};

  void addChat(String id, List<Map<String, dynamic>> list) {
    chats.insert(0, {'id': id, 'title': list.first['content']});
    messages[id] = list;
  }

  void emit(String path, String name, Object data, {int? id}) => streams[path]!.add(utf8.encode('${id == null ? '' : 'id: $id\n'}event: $name\ndata: ${jsonEncode(data)}\n\n'));

  /// Açık bağlantıları koparır.
  void cut() {
    down = true;
    for (final s in streams.values.toList()) {
      s.addError(const SocketException('koptu'));
    }
    streams.clear();
  }

  @override
  Future<http.StreamedResponse> send(http.BaseRequest request) async {
    final path = request.url.path.replaceFirst('/api/v1', '');
    calls.add('${request.method} $path');
    if (down) throw const SocketException('yok');
    if (path == '/events' || path.endsWith('/stream')) {
      late final StreamController<List<int>> c;
      c = StreamController<List<int>>(
        onCancel: () {
          if (streams[path] == c) streams.remove(path);
        },
      );
      streams[path] = c;
      return http.StreamedResponse(c.stream, 200);
    }
    final body = request is http.Request && request.headers['Content-Type'] != 'audio/wav' && request.body.isNotEmpty ? jsonDecode(request.body) as Map<String, dynamic> : <String, dynamic>{};
    // Telefonun ürettiği kimlikler rastgeledir; beklenen gövdeyle karşılaştırılmaz.
    if (body.isNotEmpty) bodies.add({...body}..removeWhere((k, v) => k == 'id' && '$v'.length == 26));
    if (path.contains('/messages/') && path.endsWith('/speech')) {
      final n = int.parse(request.url.queryParameters['n']!);
      return http.StreamedResponse(Stream.value(utf8.encode(n < sentences.length ? sentences[n] : '')), n < sentences.length ? 200 : 204);
    }
    if (path.endsWith('/export')) {
      final format = request.url.queryParameters['format'];
      return http.StreamedResponse(
        Stream.value(utf8.encode('belge')),
        200,
        headers: {'content-disposition': "attachment; filename*=utf-8''%C4%B1%C5%9F%20plan%C4%B1.$format", 'content-type': 'application/$format'},
      );
    }
    final (status, reply) = handle(request.method, path, body);
    if (loseReplies && path.endsWith('/messages')) throw const SocketException('cevap yolda kayboldu');
    return http.StreamedResponse(Stream.value(utf8.encode(jsonEncode(reply))), status, headers: {if (path == '/pairing/claim') 'set-cookie': 'hub_device=anahtar; Path=/'});
  }

  (int, Object) handle(String method, String path, Map<String, dynamic> body) {
    final part = path.split('/');
    if (guest && const ['/projects', '/assistants', '/collections', '/memories', '/web-search', '/tools', '/skills'].contains(path)) {
      return (
        403,
        {
          'error': {'code': 'not_allowed'},
        },
      );
    }
    switch (path) {
      case '/skills':
        return (200, {'skills': skills});
      case '/session':
        return (
          200,
          {
            'user': {'role': owner ? 'owner' : 'member'},
          },
        );
      case '/jobs' when method == 'POST':
        addChat('g', [message('u', 'user', body['goal'] as String), message('a', 'assistant', '')]);
        return (
          200,
          {
            'job': {'id': 'j1', 'chatId': 'g', 'status': 'planning'},
          },
        );
      case '/jobs':
        return (200, {'jobs': jobs});
      case '/schedules' when method == 'POST':
        schedules.add({...body, 'id': 's1', 'enabled': true});
        return (200, {'schedule': schedules.last});
      case '/schedules':
        return (200, {'schedules': schedules});
      case '/users' when method == 'POST':
        users.add({...body, 'id': 'k1', 'usedToday': 0});
        return (200, {'users': users});
      case '/users':
        return (200, {'users': users});
      case '/studies' when method == 'POST':
        studies.add({...body, 'id': 'd1', 'fileName': 'not.txt', 'status': 'complete', 'wanted': body['count'], 'count': items.length});
        return (200, {'study': studies.last});
      case '/studies':
        return (200, {'studies': studies});
      case '/studies/d1':
        return (200, {'study': studies.last, 'items': items});
      case '/files/dosya1':
        return (
          200,
          {
            'parts': [
              {'label': 'satır 1', 'text': 'Giriş. Hücre canlının en küçük birimidir. Son.'},
            ],
          },
        );
      case '/pairing/claim':
        return body['code'] == '123456'
            ? (200, {'ok': true})
            : (
                403,
                {
                  'error': {'code': 'bad_code'},
                },
              );
      case '/chats' when method == 'POST':
        newest = body['id'] as String;
        if (!messages.containsKey(newest)) {
          chats.insert(0, {'id': newest, 'title': ''});
          messages[newest] = [];
        }
        return (201, {'chat': chats.first});
      case '/chats':
        return (200, {'chats': chats});
      case '/speech':
        return (200, {'ready': canDictate});
      case '/voice':
        return (200, {'ready': sentences.isNotEmpty});
      case '/speech/transcribe':
        return (200, {'text': heard});
      case '/models':
        return (
          200,
          {
            'models': [
              for (final m in models) {'name': m, 'tools': true},
            ],
          },
        );
      case '/update':
        return guest
            ? (
                403,
                {
                  'error': {'code': 'not_allowed'},
                },
              )
            : (200, update);
      case '/update/check':
        return (200, update = {...update, 'checked': true, 'latest': '6.4.0'});
      case '/update/install':
        return (200, update = {...update, 'phase': 'switching'});
      case '/app':
        return (200, {'version': app, 'sizeBytes': 1});
      case '/tools':
        return (200, {'tools': const <Object>[], 'scores': const <Object>[]});
      case '/web-search':
        return (200, {'ready': canSearch});
      case '/memories':
        return (200, {'memories': memories});
      case '/folders':
        return (200, {'folders': folders});
      case '/projects':
        return (200, {'projects': projects});
      case '/assistants' || '/collections':
        return (200, {part[1]: const <Object>[]});
      case '/files':
        return (
          200,
          {
            'file': {'id': 'dosya1', 'name': body['name']},
          },
        );
    }
    if (part[1] == 'chats' && part.length == 4 && part[3] == 'messages') {
      final list = messages[part[2]]!, n = list.length;
      if (list.any((m) => m['id'] == body['id'])) return (200, {'duplicate': true});
      chats.firstWhere((c) => c['id'] == part[2])['title'] = body['content'];
      list
        ..add({'id': body['id'], 'role': 'user', 'content': body['content']})
        ..add({'id': 'a$n', 'role': 'assistant', 'content': '', 'status': 'running', 'runId': 'r$n', 'model': body['model']});
      return (202, {'runId': 'r$n'});
    }
    if (part[1] == 'artifacts') {
      return (
        200,
        {
          'artifact': {'title': 'Kahve', 'content': '## Fiyat\n\nUcuzdur [\\[1\\]](https://site.org).'},
        },
      );
    }
    if (part[1] == 'chats' && part.length == 3) return (200, {'chat': <String, dynamic>{}, 'messages': messages[part[2]], 'job': job});
    return (200, {'ok': true});
  }
}

Map<String, dynamic> message(String id, String role, String content, {Map<String, dynamic> more = const {}}) => {'id': id, 'role': role, 'content': content, 'status': 'complete', ...more};

/// Uygulamayı eşleşmiş ya da eşleşmemiş olarak açar.
Future<void> openApp(WidgetTester tester, FakeServer server, FakeDevice device, {bool paired = true, String language = 'tr'}) async {
  await loadStrings(from: _Bundle(), language: language);
  if (paired) device.vault['connection'] = jsonEncode({'base': 'https://pc.ts.net', 'token': 'anahtar'});
  await tester.pumpWidget(ProviderScope(retry: (_, _) => null, overrides: [deviceProvider.overrideWithValue(device), httpProvider.overrideWithValue(server)], child: const HubApp()));
  await settle(tester);
}

/// Bekleyen isteklerin ve kısa geçişlerin bitmesini bekler; açık akışlar yüzünden pumpAndSettle kullanılmaz.
Future<void> settle(WidgetTester tester) async {
  for (var i = 0; i < 12; i++) {
    await tester.pump(const Duration(milliseconds: 50));
  }
}

/// Zamanlayıcıların bitmesi için uygulamayı kapatır.
Future<void> closeApp(WidgetTester tester) async {
  await tester.pumpWidget(const SizedBox());
  await tester.pump(const Duration(minutes: 3));
}

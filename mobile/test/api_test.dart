import 'dart:async';
import 'dart:convert';
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';
import 'package:local_ai_hub/api.dart';

http.StreamedResponse sse(String text) => http.StreamedResponse(Stream.value(utf8.encode(text)), 200);

void main() {
  test('adres ve kod bağlantıdan ayrılır, güvensiz adres kabul edilmez', () {
    final a = parseAddress(' https://pc.tail1.ts.net/pair#123456 ');
    expect('${a.base}', 'https://pc.tail1.ts.net');
    expect(a.code, '123456');
    expect('${parseAddress('pc.tail1.ts.net').base}', 'https://pc.tail1.ts.net');
    for (final bad in ['http://pc.tail1.ts.net', 'http://127.0.0.1:7410', '', 'pc', 'https://a@b.ts.net']) {
      expect(() => parseAddress(bad), throwsA(isA<ApiException>()), reason: bad);
    }
    expect('${parseAddress('http://127.0.0.1:7412', allowLocal: true).base}', 'http://127.0.0.1:7412');
    expect(() => parseAddress('http://192.168.1.2', allowLocal: true), throwsA(isA<ApiException>()));
  });

  test('eşleşme çerezi saklanır ve her istekle gider', () async {
    final client = MockClient((r) async {
      if (r.url.path.endsWith('/pairing/claim')) {
        return http.Response('{"ok":true}', 200, headers: {'set-cookie': 'hub_device=abc_1; Path=/; HttpOnly; Secure'});
      }
      return http.Response(jsonEncode({'cookie': r.headers['Cookie']}), 200);
    });
    final c = await Api.pair(client, Uri.parse('https://pc.ts.net'), '123456', 'A34');
    expect(c.token, 'abc_1');
    expect((await Api(c, client).get('/chats'))['cookie'], 'hub_device=abc_1');
    expect(Connection.fromJson(jsonDecode(jsonEncode(c)) as Map<String, dynamic>).token, 'abc_1');
  });

  test('hatalar koda çevrilir, iptal edilen cihaz haber verilir', () async {
    var unpaired = 0;
    Api api(Future<http.Response> Function() reply) => Api(Connection(Uri.parse('https://pc.ts.net'), 'x'), MockClient((_) => reply()), onUnpaired: () => unpaired++);
    Matcher code(String c) => throwsA(isA<ApiException>().having((e) => e.code, 'code', c));
    await expectLater(api(() async => http.Response('{"error":{"code":"chat_busy"}}', 409)).get('/x'), code('chat_busy'));
    await expectLater(api(() async => http.Response('<html>', 502)).get('/x'), code('network'));
    await expectLater(api(() async => throw const SocketException('yok')).get('/x'), code('network'));
    await expectLater(api(() async => http.Response('{"error":{"code":"unpaired"}}', 401)).get('/x'), code('unpaired'));
    expect(unpaired, 1);
  });

  test('olay akışı parçalanmış gelse de okunur', () async {
    final body = utf8.encode('event: snapshot\ndata: {"content":"şöyle"}\n\n: bekle\n\nid: 7\nevent: delta\ndata: {"text":"ğ"}\n\n');
    final client = MockClient.streaming(
      (_, _) async => http.StreamedResponse(
        Stream.fromIterable([
          for (final b in body) [b],
        ]),
        200,
      ),
    );
    final events = await Api(Connection(Uri.parse('https://pc.ts.net'), ''), client).events('/runs/1/stream').toList();
    expect(events.map((e) => e.name), ['snapshot', 'beat', 'delta']);
    expect(events[0].data['content'], 'şöyle');
    expect(events[2].id, '7');
  });

  test('dinleyen bırakınca bağlantı hemen kapanır', () async {
    var closed = false;
    final body = StreamController<List<int>>(onCancel: () => closed = true);
    final client = MockClient.streaming((_, _) async => http.StreamedResponse(body.stream, 200));
    final sub = Api(Connection(Uri.parse('https://pc.ts.net'), ''), client).events('/events').listen(null);
    await pumpEventQueue();
    await sub.cancel();
    await pumpEventQueue();
    expect(closed, isTrue);
  });

  test('dil dosyası web ile aynıdır', () {
    for (final name in ['tr', 'en']) {
      final known = {
        for (final file in ['assets/$name.json', 'assets/${name}_mobile.json']) ...(jsonDecode(File(file).readAsStringSync()) as Map).keys,
      };
      final used = {
        for (final f in Directory('lib').listSync(recursive: true).whereType<File>())
          for (final m in RegExp(r"\bt\('([^'$]+)'").allMatches(f.readAsStringSync())) m[1],
      };
      expect(used.difference(known), isEmpty, reason: '$name: metni olmayan anahtar');
    }
    expect(File('assets/tr.json').readAsStringSync(), File('../web/src/locales/tr.json').readAsStringSync(), reason: 'web/src/locales/tr.json dosyasını assets/ altına kopyala');
  });
}

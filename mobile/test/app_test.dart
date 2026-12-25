import 'dart:typed_data';

import 'package:flutter_test/flutter_test.dart';
import 'package:local_ai_hub/device.dart';
import 'package:local_ai_hub/screens/conversation.dart';
import 'package:material_ui/material_ui.dart';

import 'fakes.dart';

void main() {
  late FakeServer server;
  late FakeDevice device;
  setUp(() {
    server = FakeServer();
    device = FakeDevice();
  });

  Future<void> ask(WidgetTester tester, String text) async {
    await tester.enterText(find.byType(TextField), text);
    await tester.pump();
    await tester.tap(find.byTooltip('Gönder'));
    await settle(tester);
  }

  testWidgets('yapıştırılan bağlantıyla eşleşir, iptal edilince telefonda bir şey kalmaz', (tester) async {
    await openApp(tester, server, device, paired: false);
    await tester.enterText(find.byType(TextField).first, 'https://pc.tail1.ts.net/pair#123456');
    await tester.pump();
    await tester.tap(find.text('Eşle'));
    await settle(tester);
    expect(device.vault['connection'], contains('anahtar'));
    expect(server.bodies.first, {'code': '123456', 'name': 'A34'});
    expect(find.text('Ne sormak istersin?'), findsOneWidget);
    await tester.tap(find.byTooltip('Sohbet listesi'));
    await settle(tester);
    await tester.tap(find.text('Ayarlar'));
    await settle(tester);
    await tester.tap(find.text('Bu telefonun eşleşmesini kaldır'));
    await settle(tester);
    expect(device.vault, isEmpty);
    expect(find.text('Eşle'), findsOneWidget);
    await closeApp(tester);
  });

  testWidgets('görev kararı telefondan verilir', (tester) async {
    server.addChat('g', [
      {'id': 'u', 'role': 'user', 'content': 'Rapor hazırla', 'createdAt': 1},
    ]);
    server.job = {
      'id': 'j1',
      'status': 'paused',
      'reason': 'time',
      'limitMinutes': 30,
      'limitCalls': 10,
      'spentMs': 1800000,
      'calls': 4,
      'steps': [
        {'title': 'Bul', 'status': 'done'},
        {'title': 'Yaz', 'status': 'pending'},
      ],
    };
    await openApp(tester, server, device);
    await tester.tap(find.byTooltip('Sohbet listesi'));
    await settle(tester);
    await tester.tap(find.text('Rapor hazırla'));
    await settle(tester);
    expect(find.text('30 dakikalık sınır doldu.'), findsOneWidget);
    server.job = {...server.job!, 'status': 'running', 'reason': ''};
    await tester.tap(find.text('Sürdür'));
    await settle(tester);
    expect(server.calls, contains('POST /jobs/j1'));
    expect(server.bodies.last, {'action': 'continue'});
    expect(find.text('Görev sürüyor'), findsOneWidget);
    server.job = {...server.job!, 'kind': 'research', 'status': 'complete', 'artifactId': 'a1'};
    server.emit('/events', 'change', {'id': 'g'});
    await settle(tester);
    await tester.tap(find.text('Raporu aç'));
    await settle(tester);
    expect(find.text('Fiyat'), findsOneWidget);
    expect(find.textContaining('Ucuzdur [1]', findRichText: true), findsOneWidget);
    await closeApp(tester);
  });

  testWidgets('yanlış kod açıklanır', (tester) async {
    await openApp(tester, server, device, paired: false);
    await tester.enterText(find.byType(TextField).first, 'pc.tail1.ts.net');
    await tester.enterText(find.byType(TextField).last, '000000');
    await tester.tap(find.text('Eşle'));
    await settle(tester);
    expect(find.textContaining('Kod'), findsWidgets);
    expect(device.vault, isEmpty);
    await closeApp(tester);
  });

  testWidgets('soru sorulur, cevap akar, bağlantı kopup gelince tam görünür', (tester) async {
    await openApp(tester, server, device);
    await ask(tester, 'merhaba');
    expect(server.bodies.last, {'content': 'merhaba', 'model': 'qwen2.5:7b'});
    const stream = '/runs/r0/stream';
    server.emit(stream, 'snapshot', {'content': 'Se'});
    server.emit(stream, 'delta', {'text': 'lam'});
    await settle(tester);
    expect(find.text('Selam'), findsOneWidget);

    server.cut();
    await settle(tester);
    expect(find.textContaining('Bilgisayara ulaşılamıyor'), findsOneWidget);
    expect(find.text('Selam'), findsOneWidget, reason: 'eldeki metin kaybolmaz');
    server.down = false;
    server.messages[server.newest]!.last.addAll({'content': 'Selam, nasılsın?', 'status': 'complete'});
    await tester.pump(const Duration(seconds: 4));
    await settle(tester);
    expect(find.text('Selam, nasılsın?'), findsOneWidget);
    expect(find.textContaining('Bilgisayara ulaşılamıyor'), findsNothing);
    await closeApp(tester);
  });

  testWidgets('misafir sohbet eder, web ve araç görmez', (tester) async {
    server.guest = true;
    await openApp(tester, server, device);
    await ask(tester, 'https://ornek.example nedir');
    expect(server.bodies.last, {'content': 'https://ornek.example nedir', 'model': 'qwen2.5:7b'});
    expect(find.widgetWithText(FilterChip, 'Araçlar'), findsNothing);
    await closeApp(tester);
  });

  testWidgets('başka cihazdaki değişiklik görünür', (tester) async {
    server.addChat('x', [message('u', 'user', 'soru'), message('a', 'assistant', 'cevap')]);
    await openApp(tester, server, device);
    await tester.tap(find.byTooltip('Sohbet listesi'));
    await settle(tester);
    await tester.tap(find.text('soru'));
    await settle(tester);
    expect(find.text('cevap'), findsOneWidget);
    server.messages['x']!.addAll([message('u2', 'user', 'bilgisayardan'), message('a2', 'assistant', 'yeni cevap')]);
    server.emit('/events', 'change', {'seq': 1, 'kind': 'chat', 'id': 'x'}, id: 1);
    await settle(tester);
    expect(find.text('yeni cevap'), findsOneWidget);
    await closeApp(tester);
  });

  testWidgets('dosya, proje ve web araması isteğe girer', (tester) async {
    server
      ..canSearch = true
      ..projects.add({'id': 'p1', 'name': 'Tez', 'model': ''});
    device.files = [
      PickedFile('not.txt', 'text/plain', Uint8List.fromList([97])),
    ];
    await openApp(tester, server, device);
    await tester.tap(find.byTooltip('Ekle'));
    await settle(tester);
    await tester.tap(find.text('Dosya seç'));
    await settle(tester);
    expect(find.text('not.txt'), findsOneWidget);
    await tester.tap(find.text("Web'de ara"));
    await tester.pump();
    await tester.ensureVisible(find.text('Proje yok'));
    await tester.pump();
    await tester.tap(find.text('Proje yok'));
    await settle(tester);
    await tester.tap(find.text('Tez').last);
    await settle(tester);
    await ask(tester, 'özetle');
    expect(server.bodies, contains(equals({'model': 'qwen2.5:7b', 'projectId': 'p1'})));
    expect(server.bodies.last, {
      'content': 'özetle',
      'model': 'qwen2.5:7b',
      'files': ['dosya1'],
      'web': true,
    });
    await closeApp(tester);
  });

  testWidgets('kaynak açılır, hatıra önerisi onaylanır', (tester) async {
    server
      ..addChat('x', [
        message('u', 'user', 'soru'),
        message(
          'a',
          'assistant',
          'Salı [1]',
          more: {
            'sources': [
              {'n': 1, 'fileId': 'f', 'name': 'a.md', 'label': 'satır 1', 'text': 'Toplantı salı', 'url': 'https://a.example/'},
            ],
          },
        ),
      ])
      ..memories.add({'id': 'm1', 'text': "Ankara'da yaşıyor", 'suggested': true});
    await openApp(tester, server, device);
    await tester.tap(find.byTooltip('Sohbet listesi'));
    await settle(tester);
    await tester.tap(find.text('soru'));
    await settle(tester);
    await tester.tap(find.text('Hatırla'));
    await settle(tester);
    expect(server.bodies.last, {'id': 'm1', 'text': "Ankara'da yaşıyor"});
    await tester.tap(find.text('1. a.md, satır 1'));
    await settle(tester);
    expect(find.text('Toplantı salı'), findsOneWidget);
    await tester.tap(find.text('Sayfayı aç'));
    expect(device.opened, ['https://a.example/']);
    await closeApp(tester);
  });

  testWidgets('geri tuşu önce çekmeceyi, sonra sohbeti kapatır', (tester) async {
    server.addChat('x', [message('u', 'user', 'soru'), message('a', 'assistant', 'cevap')]);
    await openApp(tester, server, device);
    await tester.tap(find.byTooltip('Sohbet listesi'));
    await settle(tester);
    await tester.tap(find.text('soru'));
    await settle(tester);
    await tester.tap(find.byTooltip('Sohbet listesi'));
    await settle(tester);
    await tester.binding.handlePopRoute();
    await settle(tester);
    expect(find.text('Ayarlar'), findsNothing);
    expect(find.text('cevap'), findsOneWidget);
    await tester.binding.handlePopRoute();
    await settle(tester);
    expect(find.text('Ne sormak istersin?'), findsOneWidget);
    await closeApp(tester);
  });

  testWidgets('bildirime dokununca sohbet açılır, süren cevap arka planda beklenir', (tester) async {
    server
      ..addChat('x', [
        message('u', 'user', 'soru'),
        message('a', 'assistant', '', more: {'status': 'running', 'runId': 'r'}),
      ])
      ..addChat('y', [message('u2', 'user', 'öteki'), message('a2', 'assistant', 'öteki cevap')]);
    device.waiting = {'chat': 'x'};
    await openApp(tester, server, device);
    expect(find.text('soru'), findsWidgets);
    expect(device.watched, 1);
    expect(device.seenChats, contains('x'));
    device.arrive({'chat': 'y'});
    await settle(tester);
    expect(find.text('öteki cevap'), findsOneWidget);
    await closeApp(tester);
  });

  testWidgets('servis ve uygulama telefondan güncellenir', (tester) async {
    server.app = '6.3.0';
    await openApp(tester, server, device);
    await tester.tap(find.byTooltip('Sohbet listesi'));
    await settle(tester);
    await tester.tap(find.text('Ayarlar'));
    await settle(tester);
    expect(find.text('Güncelle'), findsNothing);
    await tester.tap(find.text('Denetle'));
    await settle(tester);
    expect(find.text('Sürüm 6.4.0 yayımlanmış.'), findsOneWidget);
    await tester.tap(find.text('Kur'));
    await settle(tester);
    expect(find.textContaining('Yeni sürüm açılıyor'), findsOneWidget);
    server.update = {'version': '6.4.0', 'enabled': true, 'checked': false, 'phase': '', 'done': 0, 'total': 0};
    server.app = '6.4.0';
    await tester.pump(const Duration(seconds: 3));
    await settle(tester);
    expect(find.text('Bilgisayar güncellendi.'), findsOneWidget);
    await tester.tap(find.text('Güncelle'));
    await settle(tester);
    expect(device.installs, 1);
    device.canInstall = false;
    await tester.tap(find.text('Güncelle'));
    await settle(tester);
    expect(find.textContaining('indirilemedi ya da kurulamadı'), findsOneWidget);
    await closeApp(tester);
  });

  testWidgets('telefon İngilizceyse arayüz de İngilizcedir', (tester) async {
    await openApp(tester, server, device, language: 'en');
    expect(find.text('What do you want to ask?'), findsOneWidget);
    await closeApp(tester);
  });

  testWidgets('arka plan denetimi kapatılınca kapalı kalır', (tester) async {
    await openApp(tester, server, device);
    expect(device.background, isTrue);
    await tester.tap(find.byTooltip('Sohbet listesi'));
    await settle(tester);
    await tester.tap(find.text('Ayarlar'));
    await settle(tester);
    await tester.tap(find.byType(Switch));
    await settle(tester);
    expect((device.background, device.vault['background']), (false, 'off'));
    await closeApp(tester);
  });

  testWidgets('paylaşılan bağlantı tek dokunuşla sorulur', (tester) async {
    device.waiting = {'text': 'Haber https://a.example/x', 'files': <Object?>[]};
    await openApp(tester, server, device);
    expect(find.text('Bağlantıyı aç'), findsOneWidget);
    await tester.tap(find.text('Özetle'));
    await settle(tester);
    expect(server.bodies.last, {'content': 'Bunu kısaca özetle.\n\nHaber https://a.example/x', 'model': 'qwen2.5:7b', 'web': true});
    await closeApp(tester);
  });

  testWidgets('paylaşılan dosya açık sohbete değil yeni soruya eklenir', (tester) async {
    server.addChat('x', [message('u', 'user', 'soru'), message('a', 'assistant', 'cevap')]);
    device.waiting = {'chat': 'x'};
    await openApp(tester, server, device);
    device.arrive({
      'text': '',
      'files': [
        {
          'name': 'not.txt',
          'type': 'text/plain',
          'bytes': Uint8List.fromList([97]),
        },
      ],
    });
    await settle(tester);
    expect(find.text('Yeni sohbet'), findsOneWidget);
    await tester.tap(find.text('Türkçeye çevir'));
    await settle(tester);
    expect(server.bodies.last, {
      'content': 'Bunu Türkçeye çevir.',
      'model': 'qwen2.5:7b',
      'files': ['dosya1'],
    });
    await closeApp(tester);
  });

  testWidgets('kısayol kamerayı açar, fotoğraf eklenir', (tester) async {
    device
      ..files = [
        PickedFile('not.txt', 'text/plain', Uint8List.fromList([97])),
      ]
      ..waiting = {'camera': true};
    await openApp(tester, server, device);
    expect(find.text('not.txt'), findsOneWidget);
    await closeApp(tester);
  });

  testWidgets('uçak kipinde son sohbetler okunur, eşleşme kalkınca kopya silinir', (tester) async {
    server.addChat('x', [message('u', 'user', 'soru'), message('a', 'assistant', 'cevap')]);
    await openApp(tester, server, device);
    await closeApp(tester);
    server.down = true;
    await openApp(tester, server, device);
    expect(find.textContaining('Bilgisayara ulaşılamıyor'), findsOneWidget);
    await tester.tap(find.byTooltip('Sohbet listesi'));
    await settle(tester);
    await tester.tap(find.text('soru'));
    await settle(tester);
    expect(find.text('cevap'), findsOneWidget);
    await tester.tap(find.byTooltip('Sohbet listesi'));
    await settle(tester);
    await tester.tap(find.text('Ayarlar'));
    await settle(tester);
    await tester.tap(find.text('Bu telefonun eşleşmesini kaldır'));
    await settle(tester);
    expect(device.vault, isEmpty);
    await closeApp(tester);
  });

  testWidgets('silinen sohbetin kopyası telefonda kalmaz', (tester) async {
    server.addChat('x', [message('u', 'user', 'soru'), message('a', 'assistant', 'cevap')]);
    await openApp(tester, server, device);
    expect(device.vault.keys, contains('cache/chats/x'));
    server.chats.clear();
    server.emit('/events', 'change', {'seq': 1, 'kind': 'chat', 'id': 'x'}, id: 1);
    await settle(tester);
    expect(device.vault.keys, isNot(contains('cache/chats/x')));
    await closeApp(tester);
  });

  testWidgets('bağlantı yokken yazılan sorular sırayla ve birer kez gider', (tester) async {
    await openApp(tester, server, device);
    server.cut();
    await settle(tester);
    await ask(tester, 'ilk');
    await ask(tester, 'ikinci');
    expect(find.text('Bağlantı gelince gönderilecek.'), findsNWidgets(2));
    await closeApp(tester);

    // Yeniden açılışta sıra durur. İlk isteğin cevabı yolda kaybolur, mesaj yine de bir kez kaydedilir.
    server
      ..down = false
      ..loseReplies = true;
    await openApp(tester, server, device);
    expect(server.messages[server.newest]!.where((m) => m['content'] == 'ilk'), hasLength(1));
    server.loseReplies = false;
    server.cut();
    server.down = false;
    await tester.pump(const Duration(seconds: 4));
    await settle(tester);
    expect(
      [
        for (final m in server.messages[server.newest]!)
          if (m['role'] == 'user') m['content'],
      ],
      ['ilk', 'ikinci'],
    );
    expect(device.vault.keys, isNot(contains('outbox')));
    await closeApp(tester);
  });

  testWidgets('konuşma yazıya dökülüp soruya eklenir, ses dosyası belge olur', (tester) async {
    server
      ..canDictate = true
      ..heard = 'hava nasıl';
    await openApp(tester, server, device);
    await tester.tap(find.byTooltip('Sesle yaz'));
    await settle(tester);
    expect(find.textContaining('Dinliyor'), findsOneWidget);
    await tester.tap(find.text('Yazıya dök'));
    await settle(tester);
    expect(find.text('hava nasıl'), findsOneWidget);
    expect(server.messages, isEmpty);
    device.files = [PickedFile('kayıt.m4a', 'audio/wav', Uint8List(44))];
    await tester.tap(find.byTooltip('Ekle'));
    await settle(tester);
    await tester.tap(find.text('Dosya seç'));
    await settle(tester);
    expect(find.text('kayıt.m4a.txt'), findsOneWidget);
    device.microphone = false;
    await tester.tap(find.byTooltip('Sesle yaz'));
    await settle(tester);
    expect(find.textContaining('mikrofon izni'), findsOneWidget);
    await closeApp(tester);
  });

  testWidgets('cevap cümle cümle okunur ve kesilir', (tester) async {
    server
      ..sentences = ['Bir.', 'İki.', 'Üç.']
      ..addChat('x', [message('u', 'user', 'soru'), message('a', 'assistant', 'Bir. İki. Üç.')]);
    await openApp(tester, server, device);
    await tester.tap(find.byTooltip('Sohbet listesi'));
    await settle(tester);
    await tester.tap(find.text('soru'));
    await settle(tester);
    await tester.tap(find.byTooltip('Sesli oku'));
    await settle(tester);
    expect(device.played, ['Bir.']);
    device.playing!.complete(true);
    await settle(tester);
    expect(device.played, ['Bir.', 'İki.']);
    await tester.tap(find.byTooltip('Okumayı durdur'));
    await settle(tester);
    expect(device.played, ['Bir.', 'İki.']);
    expect(find.byTooltip('Sesli oku'), findsOneWidget);
    await closeApp(tester);
  });

  testWidgets('sıradaki soru silinebilir', (tester) async {
    await openApp(tester, server, device);
    server.cut();
    await settle(tester);
    await ask(tester, 'vazgeçilecek');
    await tester.tap(find.byTooltip('Sohbet listesi'));
    await settle(tester);
    expect(find.text('Gönderilmeyi bekleyenler'), findsOneWidget);
    await tester.binding.handlePopRoute();
    await settle(tester);
    await tester.tap(find.text('Vazgeç'));
    await settle(tester);
    expect(find.text('vazgeçilecek'), findsNothing);
    expect(device.vault.keys, isNot(contains('outbox')));
    await closeApp(tester);
  });

  test('kaynak numaraları kod dışında bağlantı olur', () {
    expect(linkCitations('a [1] `x[1]` [1, 2] [9]', 2), 'a [[1]](source:1) `x[1]` [[1]](source:1)[[2]](source:2) [9]');
  });

  testWidgets('araç onayı telefondan verilir', (tester) async {
    await openApp(tester, server, device);
    await tester.tap(find.widgetWithText(FilterChip, 'Araçlar'));
    await tester.pump();
    expect(find.textContaining('ölçülmedi'), findsOneWidget);
    await ask(tester, 'hava nasıl');
    expect(server.bodies.last, {'content': 'hava nasıl', 'model': 'qwen2.5:7b', 'tools': true});
    const call = {
      'id': 'k1',
      'name': 'web_search',
      'level': 'network',
      'arguments': {'query': 'hava durumu'},
      'createdAt': 1,
    };
    const stream = '/runs/r0/stream';
    server.emit(stream, 'snapshot', {
      'content': '',
      'calls': [
        {...call, 'status': 'waiting', 'canRemember': true},
      ],
    });
    await settle(tester);
    expect(find.text('hava durumu'), findsOneWidget);
    await tester.tap(find.text('İzin ver'));
    await settle(tester);
    expect(server.calls, contains('POST /runs/r0/calls/k1'));
    expect(server.bodies.last, {'decision': 'once'});
    server.emit(stream, 'state', {
      'calls': [
        {...call, 'status': 'done', 'result': 'güneşli'},
      ],
    });
    await settle(tester);
    expect(find.text('İzin ver'), findsNothing);
    await tester.tap(find.text('bitti'));
    await settle(tester);
    expect(find.text('güneşli'), findsOneWidget);
    await closeApp(tester);
  });
}

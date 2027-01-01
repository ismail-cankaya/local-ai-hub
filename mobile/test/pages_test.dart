import 'dart:typed_data';

import 'package:flutter_test/flutter_test.dart';
import 'package:local_ai_hub/device.dart';
import 'package:local_ai_hub/screens/forms.dart';
import 'package:material_ui/material_ui.dart';

import 'fakes.dart';

void main() {
  late FakeServer server;
  late FakeDevice device;
  setUp(() {
    server = FakeServer();
    device = FakeDevice();
  });

  Future<void> tap(WidgetTester tester, Finder what) async {
    await tester.ensureVisible(what);
    await tester.pump();
    await tester.tap(what);
    await settle(tester);
  }

  Future<void> open(WidgetTester tester, String page) async {
    await openApp(tester, server, device);
    await tap(tester, find.byTooltip('Sohbet listesi'));
    await tap(tester, find.text(page));
  }

  Future<void> choose(WidgetTester tester, String current, String next) async {
    await tap(tester, find.text(current));
    await tap(tester, find.text(next).last);
  }

  Future<void> write(WidgetTester tester, String label, String text) async {
    await tester.enterText(find.widgetWithText(TextField, label), text);
    await tester.pump();
  }

  test('saat yazımı', () {
    expect(['08:30', '8.05', '0000', '24:00', '8', '12:60', ''].map(minuteOf), [510, 485, 0, null, null, null, null]);
  });

  testWidgets('görev telefondan başlatılır ve sohbeti açılır', (tester) async {
    await open(tester, 'Görevler');
    expect(find.text('Henüz görev vermedin.'), findsOneWidget);
    await tap(tester, find.byType(FloatingActionButton));
    await write(tester, 'Ne yapılsın?', 'Notları özetle');
    await tap(tester, find.text('Görevi başlat'));
    expect(server.bodies.last, {'goal': 'Notları özetle', 'model': 'qwen2.5:7b', 'minutes': 30, 'calls': 30, 'allowWeb': false, 'kind': 'task', 'askPlan': true});
    expect(find.text('Yeni görev'), findsNothing);
    expect(find.text('Notları özetle'), findsWidgets);
    await closeApp(tester);
  });

  testWidgets('belli günlere görev kurulur, kapatılır ve silinir', (tester) async {
    await open(tester, 'Görevler');
    await tap(tester, find.byType(FloatingActionButton));
    await write(tester, 'Ne yapılsın?', 'Haberleri topla');
    await choose(tester, 'Şimdi', 'Her gün ya da belli günlerde');
    await write(tester, 'Saat', '25:00');
    expect(find.text('Saati 08:30 gibi yaz.'), findsOneWidget);
    await write(tester, 'Saat', '7:45');
    await tap(tester, find.text('Paz'));
    await tap(tester, find.text('Cmt'));
    await tap(tester, find.text('Görevi kur'));
    expect(server.bodies.last, {'goal': 'Haberleri topla', 'model': 'qwen2.5:7b', 'minutes': 30, 'calls': 30, 'allowWeb': false, 'kind': 'weekly', 'minute': 465, 'weekdays': 62});
    expect(find.text('Pzt, Sal, Çar, Per, Cum, saat 07:45.'), findsOneWidget);
    await tap(tester, find.byTooltip('Düzenle'));
    expect(find.text('Haberleri topla'), findsOneWidget);
    await write(tester, 'Saat', '9:00');
    await tap(tester, find.text('Kaydet'));
    expect(server.calls, contains('PUT /schedules/s1'));
    expect(server.bodies.last, {'goal': 'Haberleri topla', 'model': 'qwen2.5:7b', 'minutes': 30, 'calls': 30, 'allowWeb': false, 'kind': 'weekly', 'minute': 540, 'weekdays': 62});
    await tap(tester, find.byType(Switch));
    expect(server.bodies.last, {'enabled': false});
    await tap(tester, find.byTooltip('Kurulu görevi sil'));
    await tap(tester, find.text('Vazgeç'));
    expect(server.calls, isNot(contains('DELETE /schedules/s1')));
    await tap(tester, find.byTooltip('Kurulu görevi sil'));
    await tap(tester, find.widgetWithText(FilledButton, 'Kurulu görevi sil'));
    expect(server.calls, contains('DELETE /schedules/s1'));
    await closeApp(tester);
  });

  testWidgets('bir kez çalışacak görev seçilen güne kurulur', (tester) async {
    await open(tester, 'Görevler');
    await tap(tester, find.byType(FloatingActionButton));
    await write(tester, 'Ne yapılsın?', 'Hatırlat');
    await choose(tester, 'Şimdi', 'Bir kez, belli bir zamanda');
    final now = DateTime.now(), tomorrow = DateTime(now.year, now.month, now.day + 1);
    await choose(tester, shortDate(now), shortDate(tomorrow));
    await tap(tester, find.text('Görevi kur'));
    expect(server.bodies.last['nextAt'], DateTime(tomorrow.year, tomorrow.month, tomorrow.day, 8).millisecondsSinceEpoch);
    await closeApp(tester);
  });

  testWidgets('plan telefonda değiştirilip onaylanır', (tester) async {
    server
      ..addChat('x', [message('u', 'user', 'iş'), message('a', 'assistant', '')])
      ..job = {
        'id': 'j1',
        'chatId': 'x',
        'status': 'waiting_plan',
        'steps': [
          {'title': 'Ara', 'status': 'pending'},
          {'title': 'Yaz', 'status': 'pending'},
        ],
      };
    device.waiting = {'chat': 'x'};
    await openApp(tester, server, device);
    await tap(tester, find.text('Planı değiştir'));
    await tester.enterText(find.descendant(of: find.byType(AlertDialog), matching: find.byType(TextField)), 'Oku\n\n Özetle ');
    await tap(tester, find.descendant(of: find.byType(AlertDialog), matching: find.text('Planı onayla ve başlat')));
    expect(server.bodies.last, {
      'action': 'approve',
      'steps': ['Oku', 'Özetle'],
    });
    await closeApp(tester);
  });

  testWidgets('nottan kart hazırlanır, bilinmeyen kart yeniden sorulur', (tester) async {
    device.files = [
      PickedFile('not.txt', 'text/plain', Uint8List.fromList([97])),
    ];
    server.items.addAll([
      {'n': 1, 'question': 'Hücre nedir?', 'answer': 'Canlının en küçük birimi', 'quote': 'Hücre canlının en küçük birimidir.', 'label': 'satır 1', 'part': 0, 'dueAt': 0},
      {
        'n': 2,
        'question': 'Kaç kromozom var?',
        'answer': '46',
        'options': ['23', '46'],
        'quote': 'yok',
        'label': 'satır 1',
        'part': 0,
        'dueAt': 0,
      },
    ]);
    await open(tester, 'Ders çalış');
    await tap(tester, find.text('Not seç'));
    await tap(tester, find.text('Hazırla'));
    expect(server.bodies.last, {'fileId': 'dosya1', 'kind': 'cards', 'model': 'qwen2.5:7b', 'count': 10});
    expect(find.text('Kalan: 2'), findsOneWidget);
    await tap(tester, find.text('Cevabı göster'));
    await tap(tester, find.text('Notta aç: satır 1'));
    expect(find.textContaining('Giriş. Hücre canlının', findRichText: true), findsOneWidget);
    await tester.tapAt(const Offset(20, 20));
    await settle(tester);
    await tap(tester, find.text('Bilemedim'));
    expect(server.bodies.last, {'known': false});
    await tap(tester, find.text('46'));
    expect(find.text('Doğru.'), findsOneWidget);
    await tap(tester, find.text('Sonraki'));
    expect(server.bodies.last, {'known': true});
    expect((find.text('Kalan: 1').evaluate().length, find.text('Hücre nedir?').evaluate().length), (1, 1));
    await tap(tester, find.text('Cevabı göster'));
    await tap(tester, find.text('Bildim'));
    expect(find.textContaining('Şimdilik tekrar edilecek'), findsOneWidget);
    await closeApp(tester);
  });

  testWidgets('özet dinlenir, sayfa kapanınca susar', (tester) async {
    server
      ..sentences = ['Hücre en küçük birimdir.']
      ..studies.add({'id': 'd1', 'fileId': 'dosya1', 'fileName': 'not.txt', 'kind': 'summary', 'status': 'complete', 'count': 1})
      ..items.add({'n': 1, 'answer': 'Hücre en küçük birimdir.', 'quote': 'q', 'label': 'satır 1'});
    await open(tester, 'Ders çalış');
    await tap(tester, find.text('not.txt'));
    await tap(tester, find.text('Sesli oku'));
    expect(find.text('Okumayı durdur'), findsOneWidget);
    await tester.binding.handlePopRoute();
    await settle(tester);
    expect(device.playing!.isCompleted, isTrue);
    await closeApp(tester);
  });

  testWidgets('sohbet belge olarak telefona kaydedilir', (tester) async {
    server.addChat('x', [message('u', 'user', 'soru'), message('a', 'assistant', 'cevap')]);
    device.waiting = {'chat': 'x'};
    await openApp(tester, server, device);
    await tap(tester, find.byTooltip('Sohbet seçenekleri'));
    await tap(tester, find.text('Belge olarak indir'));
    await tap(tester, find.text('PDF'));
    expect(device.saves, ['ış planı.pdf application/pdf belge']);
    expect(find.text('ış planı.pdf kaydedildi.'), findsOneWidget);
    device.canSave = false;
    await tap(tester, find.byTooltip('Sohbet seçenekleri'));
    await tap(tester, find.text('Belge olarak indir'));
    await tap(tester, find.text('Word (.docx)'));
    await tester.pump(const Duration(seconds: 1));
    expect(find.textContaining('telefona kaydedilemedi'), findsOneWidget);
    await closeApp(tester);
  });

  testWidgets('beceri yalnızca seçildiği soruya uygulanır', (tester) async {
    server.skills.add({'id': 'b1', 'name': 'Haftalık rapor'});
    await openApp(tester, server, device);
    await choose(tester, 'Becerisiz', 'Haftalık rapor');
    await tester.enterText(find.byType(TextField), 'yaz');
    await tester.pump();
    await tap(tester, find.byTooltip('Gönder'));
    expect(server.bodies.last, {'content': 'yaz', 'model': 'qwen2.5:7b', 'skill': 'b1'});
    expect(find.text('Becerisiz'), findsOneWidget);
    await closeApp(tester);
  });

  testWidgets('sahip telefondan kişi ekler, düzenlerken süreyi istemeden uzatmaz', (tester) async {
    server.owner = true;
    await open(tester, 'Kişiler');
    expect(find.text('Senden başka kimse yok.'), findsOneWidget);
    await tap(tester, find.text('Kişi ekle'));
    await write(tester, 'Ad', 'Ayşe');
    await choose(tester, 'Üye', 'Misafir');
    await tap(tester, find.text('Kaydet'));
    expect(server.bodies.last, {'name': 'Ayşe', 'role': 'guest', 'dailyLimit': 0, 'models': <String>[], 'days': 1});
    server.users.single['expiresAt'] = DateTime.now().add(const Duration(days: 3)).millisecondsSinceEpoch;
    await tap(tester, find.text('Erişimi kapat'));
    expect(server.calls, contains('POST /users/k1/close'));
    await closeApp(tester);
    await open(tester, 'Kişiler');
    await tap(tester, find.text('Düzenle'));
    await tap(tester, find.text('Kaydet'));
    expect(server.bodies.last, {'id': 'k1', 'name': 'Ayşe', 'role': 'guest', 'dailyLimit': 0, 'models': <String>[]});
    await closeApp(tester);
  });

  testWidgets('üye kişileri, misafir görevleri ve dersi görmez', (tester) async {
    await openApp(tester, server, device);
    await tap(tester, find.byTooltip('Sohbet listesi'));
    expect((find.text('Görevler').evaluate().length, find.text('Kişiler').evaluate().length), (1, 0));
    await closeApp(tester);
    server.guest = true;
    await openApp(tester, server, device);
    await tap(tester, find.byTooltip('Sohbet listesi'));
    expect(find.text('Görevler'), findsNothing);
    expect(find.text('Ders çalış'), findsNothing);
    await closeApp(tester);
  });
}

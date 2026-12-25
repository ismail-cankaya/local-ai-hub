import 'package:flutter_test/flutter_test.dart';
import 'package:local_ai_hub/talk.dart';

import 'fakes.dart';

List<String> detect(List<(double, int)> plan, {bool guarded = false}) {
  final events = <String>[], device = FakeDevice();
  final e = Endpointer(onStart: () => events.add('başladı'), onEnd: (wav) => events.add('bitti ${(wav.length - 44) ~/ 32}'))..guarded = guarded;
  device.sound = e.add;
  for (final (level, ms) in plan) {
    device.hear(level, ms);
  }
  return events;
}

void main() {
  test('konuşmanın başı ve sonu bulunur, kısa duraklama bölmez', () {
    final events = detect([(0.001, 1000), (0.1, 1200), (0.001, 800), (0.1, 800), (0.001, 2000)]);
    expect(events, hasLength(2));
    expect(int.parse(events.last.split(' ')[1]), inInclusiveRange(4000, 4700));
  });

  test('uğultu ve hoparlörden sızan ses söz sayılmaz', () {
    expect(detect([(0.03, 8000)]), isEmpty);
    expect(detect([(0.001, 1000), (0.02, 2000)], guarded: true), isEmpty);
    expect(detect([(0.001, 1000), (0.2, 1000), (0.001, 2000)], guarded: true), hasLength(2));
  });

  testWidgets('sesli sohbet döner, araya girince eski cevap kesilir', (tester) async {
    final server = FakeServer()
      ..canDictate = true
      ..heard = 'hava nasıl'
      ..sentences = ['Bir.', 'İki.'];
    final device = FakeDevice();
    await openApp(tester, server, device);
    Future<void> speak() async {
      device
        ..hear(0.001, 600)
        ..hear(0.3, 1000);
      await settle(tester);
      expect(find.text('Konuşuyorsun'), findsOneWidget);
      device.hear(0.001, 1600);
      await settle(tester);
    }

    await tester.tap(find.byTooltip('Sesli sohbet'));
    await settle(tester);
    expect(find.text('Seni dinliyorum'), findsOneWidget);
    await speak();
    expect(server.bodies.last['spoken'], true);
    expect(device.played, ['Bir.']);
    expect(find.textContaining('Araya girmek'), findsOneWidget);

    await speak();
    expect(device.holds, [true]);
    expect(server.calls, contains('POST /runs/r0/cancel'));
    expect(server.bodies.where((b) => b['spoken'] == true), hasLength(2));
    expect(device.played, ['Bir.', 'Bir.']);

    await tester.tap(find.text('Sohbeti bitir'));
    await settle(tester);
    expect(device.sound, isNull);
    expect(find.byTooltip('Sesli sohbet'), findsNothing, reason: 'cevap hâlâ üretiliyor olabilir');
    await closeApp(tester);
  });

  testWidgets('mikrofon izni yoksa sohbet açılmaz', (tester) async {
    final device = FakeDevice()..microphone = false;
    await openApp(
      tester,
      FakeServer()
        ..canDictate = true
        ..sentences = ['Bir.'],
      device,
    );
    await tester.tap(find.byTooltip('Sesli sohbet'));
    await settle(tester);
    expect(find.textContaining('Mikrofon açılamadı'), findsOneWidget);
    expect(find.text('Sohbeti bitir'), findsNothing);
    await closeApp(tester);
  });
}

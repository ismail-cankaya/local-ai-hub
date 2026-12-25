import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../api.dart';
import '../device.dart';
import '../models.dart';
import '../speaker.dart';
import '../state.dart';
import '../strings.dart';
import '../talk.dart';
import 'home.dart';

/// Süren sesli sohbetin durumu; yoksa null.
final talkProvider = NotifierProvider<TalkNotifier, TalkState?>(TalkNotifier.new);

/// Sesli sohbette görülen son hata; her hata yeni bir kayıttır.
final talkErrorProvider = NotifierProvider<TalkError, (int, String)>(TalkError.new);

class TalkError extends Notifier<(int, String)> {
  @override
  (int, String) build() => (0, '');
  void report(String code) => state = (state.$1 + 1, code);
}

class TalkNotifier extends Notifier<TalkState?> {
  Talk? _talk;
  String? _chatId;
  bool _tools = false;
  late Device _device;

  @override
  TalkState? build() {
    ref.watch(apiProvider);
    _device = ref.read(deviceProvider);
    ref
      ..listen(openChatProvider, (_, now) {
        if (_talk != null && now != _chatId) stop(); // başka sohbete geçildi
      })
      ..onDispose(_close);
    return null;
  }

  void _close() {
    final talk = _talk;
    if (talk == null) return;
    _talk = null;
    unawaited(_device.deafen());
    unawaited(talk.stop());
  }

  void stop() {
    _close();
    if (ref.mounted) state = null;
  }

  Future<void> start(String? chatId, {bool tools = false}) async {
    _close();
    await ref.read(speakerProvider.notifier).stop();
    late final Talk talk;
    late final Endpointer endpointer;
    talk = Talk(
      transcribe: ref.read(apiProvider).transcribe,
      ask: _ask,
      onState: (s) {
        if (_talk != talk || !ref.mounted) return;
        endpointer.guarded = s == TalkState.speaking;
        state = s;
      },
      onError: (code) => ref.mounted ? ref.read(talkErrorProvider.notifier).report(code) : null,
    );
    endpointer = Endpointer(onStart: talk.heard, onEnd: (wav) => unawaited(talk.said(wav)));
    _talk = talk;
    _chatId = chatId;
    _tools = tools;
    final opened = await _device.listen(endpointer.add, onStop: stop);
    if (_talk != talk) return; // açılırken vazgeçildi
    if (!opened) {
      stop();
      throw ApiException('no_microphone_phone');
    }
    state = TalkState.listening;
  }

  Future<Reading> _ask(String text, void Function() onSpeaking) async {
    final talk = _talk, api = ref.read(apiProvider), speaker = ref.read(speakerProvider.notifier);
    final id = await _whenFree(() => sendQuestion(ref.read, _chatId, text, spoken: true, tools: _tools));
    final last = messagesOf(await api.get('/chats/$id')).last;
    Future<void> stop() async {
      await speaker.stop();
      if (last.runId case final run?) await api.post('/runs/$run/cancel').then<void>((_) {}).onError<ApiException>((_, _) {}); // bitmiş olabilir
    }

    if (_talk != talk || !ref.mounted) return Reading(done: Future.value(), pause: () {}, resume: () {}, stop: stop);
    if (_chatId == null) {
      _chatId = id;
      ref.read(openChatProvider.notifier).open(id);
    } else {
      unawaited(ref.read(conversationProvider(id).notifier).reload());
    }
    unawaited(ref.read(libraryProvider.notifier).refresh().onError<ApiException>((_, _) {}));
    await Future<void>.value(); // sohbet değişiminin susturması okumadan önce işlensin
    return Reading(
      done: speaker.read(id, last.id, onStart: onSpeaking),
      pause: () => unawaited(_device.hold(true)),
      resume: () => unawaited(_device.hold(false)),
      stop: stop,
    );
  }

  /// Önceki cevap kesilirken servis kısa süre meşgul görünür.
  Future<T> _whenFree<T>(Future<T> Function() action) async {
    for (var i = 0; ; i++) {
      try {
        return await action();
      } on ApiException catch (e) {
        if (e.code != 'chat_busy' || i == 20) rethrow;
        await Future<void>.delayed(const Duration(milliseconds: 250));
      }
    }
  }
}

/// Sesli sohbet sürerken yazma alanının yerini alır.
class TalkBar extends ConsumerWidget {
  const TalkBar(this.state, {super.key});
  final TalkState state;
  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final scheme = Theme.of(context).colorScheme;
    final (icon, color) = switch (state) {
      TalkState.listening => (Icons.mic_none, scheme.secondary),
      TalkState.hearing => (Icons.mic, scheme.secondary),
      TalkState.speaking => (Icons.volume_up_outlined, scheme.primary),
      _ => (Icons.more_horiz, scheme.outline),
    };
    return Material(
      color: scheme.surfaceContainerLowest,
      elevation: 3,
      child: Padding(
        padding: const EdgeInsets.all(16),
        child: Row(
          spacing: 12,
          children: [
            Icon(icon, color: color, size: 28),
            Expanded(child: Semantics(liveRegion: true, child: Text(t('talk.${state.name}')))),
            FilledButton(
              style: FilledButton.styleFrom(backgroundColor: scheme.error, foregroundColor: scheme.onError),
              onPressed: ref.read(talkProvider.notifier).stop,
              child: Text(t('talk.stop')),
            ),
          ],
        ),
      ),
    );
  }
}

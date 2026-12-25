import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../api.dart';
import '../device.dart';
import '../models.dart';
import '../outbox.dart';
import '../speaker.dart';
import '../state.dart';
import '../strings.dart';
import 'chat_list.dart';
import 'composer.dart';
import 'conversation.dart';
import 'talk.dart';

/// Açık sohbet; null: yeni sohbet.
final openChatProvider = NotifierProvider<OpenChat, String?>(OpenChat.new);

class OpenChat extends Notifier<String?> {
  @override
  String? build() => null;
  void open(String? id) => state = id;
}

/// İşlemi yapar, hata olursa altta gösterir. Başarılıysa true döner.
Future<bool> attempt(BuildContext context, Future<void> Function() action) async {
  final messenger = ScaffoldMessenger.of(context);
  try {
    await action();
    return true;
  } on ApiException catch (e) {
    messenger
      ..hideCurrentSnackBar()
      ..showSnackBar(SnackBar(content: Text(errorText(e.code))));
    return false;
  }
}

class HomeScreen extends ConsumerStatefulWidget {
  const HomeScreen({super.key});
  @override
  ConsumerState<HomeScreen> createState() => _HomeScreenState();
}

class _HomeScreenState extends ConsumerState<HomeScreen> {
  late final AppLifecycleListener _lifecycle;
  bool _drawer = false;
  late final void Function() _forgetIncoming;

  Future<void> _arrived() async {
    final request = await ref.read(deviceProvider).incoming();
    if (!mounted || request == null) return;
    Navigator.of(context).popUntil((route) => route.isFirst);
    ref.read(openChatProvider.notifier).open(request['chat'] as String?);
    if (request['chat'] == null) {
      ref.read(draftProvider.notifier).set(Draft(text: request['text'] as String? ?? '', files: Device.filesOf(request['files']), camera: request['camera'] == true));
    }
  }

  @override
  void initState() {
    super.initState();
    final live = ref.read(liveProvider.notifier);
    _lifecycle = AppLifecycleListener(onResume: live.restart, onPause: live.stop);
    final device = ref.read(deviceProvider)..onIncoming(() => unawaited(_arrived()));
    _forgetIncoming = () => device.onIncoming(null);
    WidgetsBinding.instance.addPostFrameCallback((_) {
      live.start();
      unawaited(_arrived());
    });
    ref.listenManual(openChatProvider, (_, _) => unawaited(ref.read(speakerProvider.notifier).stop())); // başka sohbete geçince susar
    ref.listenManual(talkErrorProvider, (_, e) => mounted ? unawaited(attempt(context, () async => throw ApiException(e.$2))) : null);
    ref.listenManual(outboxProvider, (_, _) {}); // sıra, sohbete girilmese de gönderilir
    ref.listenManual(backgroundProvider, (_, _) {}); // denetim uygulama açılınca kurulur
  }

  @override
  void dispose() {
    _forgetIncoming();
    _lifecycle.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final chatId = ref.watch(openChatProvider);
    final online = ref.watch(liveProvider);
    final library = ref.watch(libraryProvider), talk = ref.watch(talkProvider);
    final Chat? chat = library.chats.where((c) => c.id == chatId).firstOrNull;
    final theme = Theme.of(context);
    return PopScope(
      canPop: chatId == null || _drawer, // açık çekmeceyi geri tuşu kendisi kapatır
      onPopInvokedWithResult: (popped, _) {
        if (!popped) ref.read(openChatProvider.notifier).open(null);
      },
      child: Scaffold(
        appBar: AppBar(
          title: Text(chat?.title ?? t(chatId == null || ref.watch(outboxProvider).any((o) => o.chatId == chatId) ? 'chat.new' : 'chat.loading')),
          leading: Builder(
            builder: (context) => IconButton(tooltip: t('common.menu'), icon: const Icon(Icons.menu), onPressed: Scaffold.of(context).openDrawer),
          ),
          actions: [
            if (chat != null) IconButton(tooltip: t('chat.options'), icon: const Icon(Icons.more_vert), onPressed: () => showChatOptions(context, ref, chat)),
            if (chatId != null) IconButton(tooltip: t('chat.new'), icon: const Icon(Icons.edit_square), onPressed: () => ref.read(openChatProvider.notifier).open(null)),
          ],
        ),
        onDrawerChanged: (open) => setState(() => _drawer = open),
        // Durum çubuğunun beyaz simgeleri çekmecenin üstünde de okunur.
        drawer: Drawer(
          backgroundColor: theme.appBarTheme.backgroundColor,
          child: SafeArea(
            bottom: false,
            child: Material(
              color: theme.colorScheme.surface,
              child: const SafeArea(top: false, child: ChatList()),
            ),
          ),
        ),
        body: SafeArea(
          child: Column(
            children: [
              if (!online) _Notice(t('chat.offline')),
              if (online && library.engineError != null) _Notice(errorText(library.engineError!)),
              Expanded(
                child: chatId != null
                    ? ConversationView(key: ValueKey(chatId), chatId: chatId)
                    : Center(
                        child: Padding(
                          padding: const EdgeInsets.all(24),
                          child: Text(
                            t('home.title'),
                            textAlign: TextAlign.center,
                            style: theme.textTheme.headlineSmall?.copyWith(color: theme.colorScheme.primary, fontWeight: FontWeight.w700),
                          ),
                        ),
                      ),
              ),
              if (chatId != null && !(chat?.memoryOff ?? true)) SuggestionCard(library.memories.where((m) => m.suggested).firstOrNull),
              if (talk != null) TalkBar(talk) else Composer(key: ValueKey('composer-$chatId'), chatId: chatId),
            ],
          ),
        ),
      ),
    );
  }
}

class _Notice extends StatelessWidget {
  const _Notice(this.text);
  final String text;
  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    return Semantics(
      liveRegion: true,
      child: Container(
        width: double.infinity,
        color: scheme.errorContainer,
        padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 10),
        child: Text(text, style: TextStyle(color: scheme.onErrorContainer)),
      ),
    );
  }
}

/// Asistanın önerdiği hatırayı sorar; onaylanmadan kullanılmaz.
class SuggestionCard extends ConsumerWidget {
  const SuggestionCard(this.memory, {super.key});
  final Memory? memory;
  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final m = memory;
    if (m == null) return const SizedBox.shrink();
    Future<void> answer(String method, String path, Json body) => attempt(context, () async {
      await ref.read(apiProvider).call(method, path, body);
      await ref.read(libraryProvider.notifier).refresh();
    });
    return Card(
      margin: const EdgeInsets.fromLTRB(12, 0, 12, 8),
      child: Padding(
        padding: const EdgeInsets.fromLTRB(16, 12, 8, 4),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text(t('memory.ask', {'text': m.text})),
            Row(
              children: [
                TextButton(onPressed: () => unawaited(answer('POST', '/memories', {'id': m.id, 'text': m.text})), child: Text(t('memory.approve'))),
                TextButton(onPressed: () => unawaited(answer('DELETE', '/memories/${m.id}', {})), child: Text(t('memory.reject'))),
              ],
            ),
          ],
        ),
      ),
    );
  }
}

import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../api.dart';
import '../models.dart';
import '../outbox.dart';
import '../state.dart';
import '../strings.dart';
import 'forms.dart';
import 'home.dart';
import 'jobs.dart';
import 'study.dart';
import 'updates.dart';
import 'users.dart';

/// Sabitlenenler, klasörler ve ötekiler. Arama yazılınca yerini sonuçlar alır.
class ChatList extends ConsumerStatefulWidget {
  const ChatList({super.key});
  @override
  ConsumerState<ChatList> createState() => _ChatListState();
}

class _ChatListState extends ConsumerState<ChatList> {
  List<(Chat, String)>? _hits;
  Timer? _typing;

  @override
  void dispose() {
    _typing?.cancel();
    super.dispose();
  }

  void _search(String query) {
    _typing?.cancel();
    if (query.trim().isEmpty) return setState(() => _hits = null);
    _typing = Timer(const Duration(milliseconds: 250), () async {
      try {
        final found = await ref.read(apiProvider).get('/search?q=${Uri.encodeQueryComponent(query.trim())}');
        if (mounted) setState(() => _hits = [for (final h in found['hits'] as List) (Chat(((h as Map)['chat'] as Map).cast<String, dynamic>()), h['excerpt'] as String)]);
      } on ApiException {
        if (mounted) setState(() => _hits = const []);
      }
    });
  }

  void _open(String? id) {
    ref.read(openChatProvider.notifier).open(id);
    Navigator.of(context).pop();
  }

  void _page(Widget page) {
    final navigator = Navigator.of(context)..pop();
    unawaited(navigator.push(MaterialPageRoute<void>(builder: (_) => page)));
  }

  @override
  Widget build(BuildContext context) {
    final library = ref.watch(libraryProvider), current = ref.watch(openChatProvider);
    final theme = Theme.of(context);
    Widget tile(Chat c, [String? excerpt]) => ListTile(
      dense: true,
      selected: c.id == current,
      title: Text(c.title, maxLines: 1, overflow: TextOverflow.ellipsis, style: theme.textTheme.bodyLarge),
      subtitle: excerpt == null ? null : Text(excerpt, maxLines: 2, overflow: TextOverflow.ellipsis),
      onTap: () => _open(c.id),
      onLongPress: () => unawaited(showChatOptions(context, ref, c)),
    );
    Widget heading(String text) => Padding(
      padding: const EdgeInsets.fromLTRB(16, 16, 16, 4),
      child: Text(text, style: theme.textTheme.titleSmall?.copyWith(color: theme.colorScheme.secondary)),
    );
    final known = {for (final f in library.folders) f.id};
    final pinned = library.chats.where((c) => c.pinned).toList();
    final rest = library.chats.where((c) => !c.pinned && !known.contains(c.folderId)).toList();
    final waiting = ref.watch(outboxProvider).where((o) => o.create != null).toList(); // henüz açılmamış sohbetler
    final hits = _hits;
    return Column(
      children: [
        Padding(
          padding: const EdgeInsets.fromLTRB(12, 12, 12, 4),
          child: TextField(
            onChanged: _search,
            decoration: InputDecoration(isDense: true, prefixIcon: const Icon(Icons.search), hintText: t('search.label')),
          ),
        ),
        ListTile(leading: const Icon(Icons.edit_square), title: Text(t('chat.new')), onTap: () => _open(null)),
        Expanded(
          child: ListView(
            children: [
              if (hits != null) ...[
                for (final (chat, excerpt) in hits) tile(chat, excerpt),
                if (hits.isEmpty) Padding(padding: const EdgeInsets.all(16), child: Text(t('search.none'))),
              ] else ...[
                if (waiting.isNotEmpty) heading(t('outbox.title')),
                for (final o in waiting)
                  ListTile(
                    dense: true,
                    title: Text(o.text, maxLines: 1, overflow: TextOverflow.ellipsis, style: theme.textTheme.bodyLarge),
                    onTap: () => _open(o.chatId),
                  ),
                if (pinned.isNotEmpty) heading(t('nav.pinned')),
                ...pinned.map(tile),
                for (final f in library.folders) ...[heading(f.name), ...library.chats.where((c) => !c.pinned && c.folderId == f.id).map(tile)],
                if (rest.isNotEmpty && rest.length < library.chats.length) heading(t('nav.others')),
                ...rest.map(tile),
                if (library.chats.isEmpty) Padding(padding: const EdgeInsets.all(16), child: Text(t('nav.empty'))),
              ],
            ],
          ),
        ),
        const Divider(height: 1),
        if (!library.limited) ...[
          ListTile(dense: true, leading: const Icon(Icons.checklist), title: Text(t('nav.jobs')), onTap: () => _page(const JobsScreen())),
          ListTile(dense: true, leading: const Icon(Icons.school_outlined), title: Text(t('nav.study')), onTap: () => _page(const StudyScreen())),
        ],
        if (library.owner) ListTile(dense: true, leading: const Icon(Icons.group_outlined), title: Text(t('nav.users')), onTap: () => _page(const UsersScreen())),
        ListTile(dense: true, leading: const Icon(Icons.settings_outlined), title: Text(t('settings.title')), onTap: () => unawaited(_settings())),
      ],
    );
  }

  Future<void> _settings() {
    // Eşleşme kalkınca bu ekran kapanır; pencere ona bir daha bakmamalı.
    final host = ref.read(apiProvider).connection.base.host;
    final opened = ref.read(openChatProvider.notifier), connection = ref.read(connectionProvider.notifier);
    return showDialog<void>(
      context: context,
      builder: (context) => AlertDialog(
        title: Text(t('settings.title')),
        scrollable: true,
        content: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text(t('settings.connected', {'host': host})),
            Consumer(
              builder: (_, ref, _) => SwitchListTile(
                contentPadding: EdgeInsets.zero,
                title: Text(t('settings.background')),
                subtitle: Text(t('settings.backgroundHelp')),
                value: ref.watch(backgroundProvider).value ?? true,
                onChanged: (on) => unawaited(ref.read(backgroundProvider.notifier).set(on)),
              ),
            ),
            const Updates(),
            const SizedBox(height: 12),
            Text(t('settings.forgetConfirm')),
          ],
        ),
        actions: [
          TextButton(onPressed: () => Navigator.pop(context), child: Text(t('common.cancel'))),
          TextButton(
            onPressed: () {
              Navigator.pop(context);
              opened.open(null);
              unawaited(connection.forget());
            },
            child: Text(t('settings.forget')),
          ),
        ],
      ),
    );
  }
}

/// Sohbetin adı, sabitlenmesi, klasörü, projesi ve çöp kutusu.
Future<void> showChatOptions(BuildContext context, WidgetRef ref, Chat chat) {
  final library = ref.read(libraryProvider), api = ref.read(apiProvider);
  final notifier = ref.read(libraryProvider.notifier), opened = ref.read(openChatProvider.notifier);
  return showModalBottomSheet<void>(
    context: context,
    showDragHandle: true,
    isScrollControlled: true,
    builder: (sheet) {
      Future<void> patch(Json body) async {
        Navigator.pop(sheet);
        await attempt(context, () async {
          await api.call('PATCH', '/chats/${chat.id}', body);
          await notifier.refresh();
        });
      }

      Widget pick(String label, String key, List<Named> list, String? current, String none) => Padding(
        padding: const EdgeInsets.fromLTRB(16, 4, 16, 12),
        child: DropdownButtonFormField<String>(
          initialValue: list.any((x) => x.id == current) ? current : '',
          decoration: InputDecoration(labelText: label, isDense: true),
          items: [
            DropdownMenuItem(value: '', child: Text(none)),
            for (final x in list)
              DropdownMenuItem(
                value: x.id,
                child: Text(x.name, overflow: TextOverflow.ellipsis),
              ),
          ],
          onChanged: (v) => unawaited(patch({key: v ?? ''})),
        ),
      );
      return SafeArea(
        child: SingleChildScrollView(
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              ListTile(
                leading: const Icon(Icons.edit_outlined),
                title: Text(t('chat.rename')),
                onTap: () async {
                  final title = await askText(sheet, t('chat.rename'), chat.title);
                  if (title != null && sheet.mounted) await patch({'title': title});
                },
              ),
              ListTile(
                leading: Icon(chat.pinned ? Icons.push_pin : Icons.push_pin_outlined),
                title: Text(t(chat.pinned ? 'chat.unpin' : 'chat.pin')),
                onTap: () => unawaited(patch({'pinned': !chat.pinned})),
              ),
              if (library.folders.isNotEmpty) pick(t('form.folder'), 'folderId', library.folders, chat.folderId, t('chat.noFolder')),
              if (library.projects.isNotEmpty) pick(t('composer.project'), 'projectId', library.projects, chat.projectId, t('composer.noProject')),
              ListTile(
                leading: const Icon(Icons.download_outlined),
                title: Text(t('export.as')),
                onTap: () {
                  Navigator.pop(sheet);
                  unawaited(saveDocument(context, ref, '/chats/${chat.id}/export'));
                },
              ),
              ListTile(
                leading: const Icon(Icons.delete_outline),
                title: Text(t('chat.trash')),
                onTap: () {
                  Navigator.pop(sheet);
                  unawaited(
                    attempt(context, () async {
                      await api.call('DELETE', '/chats/${chat.id}', const <String, dynamic>{});
                      opened.open(null);
                      await notifier.refresh();
                    }),
                  );
                },
              ),
            ],
          ),
        ),
      );
    },
  );
}

/// Tek satırlık ya da uzun metin sorar; vazgeçilirse null döner.
Future<String?> askText(BuildContext context, String title, String initial, {int lines = 1, String? ok}) async {
  final controller = TextEditingController(text: initial);
  final result = await showDialog<String>(
    context: context,
    builder: (context) => AlertDialog(
      title: Text(title),
      content: TextField(controller: controller, autofocus: true, minLines: lines, maxLines: max(lines, 1) * 2),
      actions: [
        TextButton(onPressed: () => Navigator.pop(context), child: Text(t('common.cancel'))),
        FilledButton(onPressed: () => Navigator.pop(context, controller.text.trim()), child: Text(ok ?? t('common.ok'))),
      ],
    ),
  );
  return result == null || result.isEmpty ? null : result;
}

int max(int a, int b) => a > b ? a : b;

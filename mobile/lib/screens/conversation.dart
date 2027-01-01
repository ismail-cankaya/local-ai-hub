import 'dart:async';

import 'package:flutter/services.dart';
import 'package:flutter_markdown_plus/flutter_markdown_plus.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../models.dart';
import '../outbox.dart';
import '../speaker.dart';
import '../state.dart';
import '../strings.dart';
import 'calls.dart';
import 'chat_list.dart';
import 'home.dart';
import 'job.dart';

final _code = RegExp(r'```[\s\S]*?(?:```|$)|`[^`]*`');
final _cite = RegExp(r'\[(\d+(?:\s*,\s*\d+)*)\](?!\()');

/// Metindeki [1] numaralarını kaynağa giden bağlantıya çevirir; kod bloklarına dokunmaz.
String linkCitations(String text, int sources) {
  if (sources == 0) return text;
  String link(String part) => part.replaceAllMapped(_cite, (m) {
    final numbers = [for (final n in m[1]!.split(',')) int.parse(n.trim())];
    return numbers.every((n) => n >= 1 && n <= sources) ? numbers.map((n) => '[[$n]](source:$n)').join() : m[0]!;
  });
  final out = StringBuffer();
  var at = 0;
  for (final m in _code.allMatches(text)) {
    out
      ..write(link(text.substring(at, m.start)))
      ..write(m[0]);
    at = m.end;
  }
  out.write(link(text.substring(at)));
  return '$out';
}

/// Metinde anılan kaynaklar; hiçbiri anılmadıysa hepsi.
List<Source> citedSources(Message m) {
  final used = {for (final c in _cite.allMatches(m.content.replaceAll(_code, ''))) ...c[1]!.split(',').map((n) => int.parse(n.trim()))};
  final shown = m.sources.where((s) => used.contains(s.n)).toList();
  return shown.isEmpty ? m.sources : shown;
}

class ConversationView extends ConsumerStatefulWidget {
  const ConversationView({super.key, required this.chatId});
  final String chatId;
  @override
  ConsumerState<ConversationView> createState() => _ConversationViewState();
}

class _ConversationViewState extends ConsumerState<ConversationView> {
  final _scroll = ScrollController();
  bool _pinned = true; // kullanıcı yukarı kaydırdıysa akan cevap onu aşağı çekmez

  @override
  void dispose() {
    _scroll.dispose();
    super.dispose();
  }

  void _stick() {
    if (!mounted || !_pinned || !_scroll.hasClients) return;
    final end = _scroll.position.maxScrollExtent;
    if ((_scroll.offset - end).abs() < 1) return;
    _scroll.jumpTo(end);
    // Liste alta indikçe gerçek boyunu öğrenir; yerine oturana kadar sürer.
    WidgetsBinding.instance.addPostFrameCallback((_) => _stick());
  }

  @override
  Widget build(BuildContext context) {
    final conversation = ref.watch(conversationProvider(widget.chatId));
    final queued = ref.watch(outboxProvider).where((o) => o.chatId == widget.chatId).toList();
    final messages = conversation.messages ?? (queued.isEmpty ? null : const <Message>[]);
    if (messages == null) {
      return Center(
        child: Padding(padding: const EdgeInsets.all(24), child: Text(conversation.error == null ? t('chat.loading') : errorText(conversation.error!))),
      );
    }
    final job = conversation.job;
    WidgetsBinding.instance.addPostFrameCallback((_) => _stick());
    return NotificationListener<ScrollUpdateNotification>(
      onNotification: (n) {
        if (n.dragDetails != null || n.scrollDelta != null && n.scrollDelta! < 0) _pinned = n.metrics.extentAfter < 60;
        return false;
      },
      child: ListView.builder(
        controller: _scroll,
        padding: const EdgeInsets.fromLTRB(16, 16, 16, 24),
        itemCount: messages.length + queued.length + (job == null ? 0 : 1),
        itemBuilder: (_, i) => i == messages.length + queued.length
            ? JobCard(key: ValueKey(job!.id), job: job, chatId: widget.chatId)
            : i >= messages.length
            ? QueuedView(queued[i - messages.length])
            : MessageView(key: ValueKey(messages[i].id), message: messages[i], chatId: widget.chatId, busy: conversation.runId != null, last: i == messages.length - 1),
      ),
    );
  }
}

/// Cevabı okur ya da susturur; ses kurulu değilken görünmez.
class SpeakButton extends ConsumerWidget {
  const SpeakButton({super.key, required this.chatId, required this.messageId});
  final String chatId, messageId;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    if (!ref.watch(libraryProvider.select((l) => l.canSpeak))) return const SizedBox.shrink();
    final speaking = ref.watch(speakerProvider) == messageId, speaker = ref.read(speakerProvider.notifier);
    return IconButton(
      visualDensity: VisualDensity.compact,
      tooltip: t(speaking ? 'voice.stop' : 'voice.read'),
      icon: Icon(speaking ? Icons.stop_circle_outlined : Icons.volume_up_outlined, size: 19),
      color: Theme.of(context).colorScheme.secondary,
      onPressed: () => unawaited(speaking ? speaker.stop() : attempt(context, () => speaker.read(chatId, messageId))),
    );
  }
}

/// Gönderilmeyi bekleyen soru.
class QueuedView extends ConsumerWidget {
  const QueuedView(this.question, {super.key});
  final Outgoing question;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final theme = Theme.of(context), error = question.error;
    final outbox = ref.read(outboxProvider.notifier);
    return Padding(
      padding: const EdgeInsets.only(top: 20, bottom: 8),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          SelectableText(
            question.text,
            style: theme.textTheme.titleMedium?.copyWith(color: theme.colorScheme.onSurfaceVariant, fontWeight: FontWeight.w700),
          ),
          Text(error == null ? t('outbox.waiting') : errorText(error), style: TextStyle(color: error == null ? theme.colorScheme.onSurfaceVariant : theme.colorScheme.error)),
          Row(
            children: [
              TextButton(onPressed: () => unawaited(outbox.remove(question.id)), child: Text(t('outbox.remove'))),
              if (error != null) TextButton(onPressed: () => unawaited(outbox.retry(question.id)), child: Text(t('outbox.retry'))),
            ],
          ),
        ],
      ),
    );
  }
}

MarkdownStyleSheet markdownStyle(ThemeData theme) {
  final scheme = theme.colorScheme;
  return MarkdownStyleSheet(
    p: theme.textTheme.bodyLarge?.copyWith(height: 1.5),
    h1: theme.textTheme.titleLarge,
    h2: theme.textTheme.titleMedium,
    h3: theme.textTheme.titleSmall,
    strong: const TextStyle(fontWeight: FontWeight.w700),
    em: const TextStyle(fontStyle: FontStyle.italic),
    code: const TextStyle(fontFamily: 'monospace', fontSize: 14),
    codeblockPadding: const EdgeInsets.all(12),
    blockSpacing: 10,
    listIndent: 22,
    tableBorder: TableBorder.all(color: scheme.outlineVariant),
    tableCellsPadding: const EdgeInsets.all(8),
    blockquotePadding: const EdgeInsets.only(left: 12),
    blockquoteDecoration: BoxDecoration(
      border: Border(left: BorderSide(color: scheme.secondary, width: 3)),
    ),
    a: TextStyle(color: scheme.secondary, decoration: TextDecoration.underline),
    codeblockDecoration: BoxDecoration(color: scheme.surfaceContainerHighest, borderRadius: BorderRadius.circular(8)),
  );
}

class MessageView extends ConsumerWidget {
  const MessageView({super.key, required this.message, required this.chatId, required this.busy, required this.last});
  final Message message;
  final String chatId;
  final bool busy, last;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final m = message, theme = Theme.of(context), scheme = theme.colorScheme;
    final conversation = ref.read(conversationProvider(chatId).notifier);
    Future<void> act(Future<void> Function() action) => attempt(context, () async {
      await action();
      await conversation.reload();
    });
    final at = m.siblings.indexOf(m.id);
    Widget step(int to, String label, IconData icon) => IconButton(
      visualDensity: VisualDensity.compact,
      tooltip: label,
      icon: Icon(icon, size: 20),
      onPressed: busy || to < 0 || to >= m.siblings.length ? null : () => unawaited(act(() => ref.read(apiProvider).post('/chats/$chatId/branch', {'messageId': m.siblings[to]}))),
    );
    final branches = [
      if (m.siblings.length > 1) ...[
        step(at - 1, t('chat.previous'), Icons.chevron_left),
        Text('${at + 1}/${m.siblings.length}', style: theme.textTheme.bodySmall),
        step(at + 1, t('chat.next'), Icons.chevron_right),
      ],
    ];
    Widget button(String label, IconData icon, VoidCallback? onPressed) =>
        IconButton(visualDensity: VisualDensity.compact, tooltip: label, icon: Icon(icon, size: 19), color: scheme.secondary, onPressed: onPressed);

    if (m.role == 'user') {
      return Padding(
        padding: const EdgeInsets.only(top: 20, bottom: 8),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            if (m.images.isNotEmpty)
              Wrap(
                spacing: 8,
                runSpacing: 8,
                children: [
                  for (final i in m.images)
                    ClipRRect(
                      borderRadius: BorderRadius.circular(8),
                      child: Image.network(
                        '${ref.read(apiProvider).uri('/images/${i.id}')}',
                        headers: ref.read(apiProvider).headers,
                        height: 120,
                        errorBuilder: (_, _, _) => const Icon(Icons.broken_image_outlined),
                      ),
                    ),
                ],
              ),
            for (final f in m.files)
              Row(
                children: [
                  Icon(Icons.description_outlined, size: 18, color: scheme.secondary),
                  const SizedBox(width: 6),
                  Expanded(child: Text(f.name)),
                ],
              ),
            SelectableText(
              m.content,
              style: theme.textTheme.titleMedium?.copyWith(color: scheme.primary, fontWeight: FontWeight.w700),
            ),
            Row(
              children: [
                button(
                  t('chat.edit'),
                  Icons.edit_outlined,
                  busy
                      ? null
                      : () async {
                          final text = await askText(context, t('chat.edit'), m.content, lines: 3);
                          if (text != null && context.mounted) await act(() => sendQuestion(ref.read, chatId, text, editOf: m.id));
                        },
                ),
                ...branches,
              ],
            ),
          ],
        ),
      );
    }

    final note = switch (m.status) {
      'failed' => errorText(m.errorCode ?? 'unknown'),
      'cancelled' || 'interrupted' || 'truncated' => t('status.${m.status}'),
      _ => null,
    };
    final waiting = !m.running || m.content.isNotEmpty || m.calls.any((c) => c.status == 'waiting')
        ? null
        : m.readingTotal > 0
        ? t('answer.reading', {'at': '${m.readingDone + 1}', 'total': '${m.readingTotal}'})
        : m.searchQuery.isNotEmpty
        ? t(m.searchQuery.startsWith('http') ? 'web.opening' : 'web.running', {'query': m.searchQuery})
        : t(m.queued ? 'answer.queued' : 'answer.thinking');
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        if (m.calls.isNotEmpty) CallsView(m),
        if (waiting != null)
          Semantics(
            liveRegion: true,
            child: Text(waiting, style: TextStyle(color: scheme.onSurfaceVariant)),
          ),
        if (m.content.isNotEmpty)
          MarkdownBody(
            data: linkCitations(m.content, m.sources.length),
            selectable: !m.running,
            styleSheet: markdownStyle(theme),
            // Uzaktaki görsel kendiliğinden yüklenmez; yalnızca adı görünür.
            imageBuilder: (uri, _, alt) => Text(alt ?? '$uri'),
            onTapLink: (_, href, _) {
              if (href == null) return;
              if (href.startsWith('source:')) return _showSource(context, ref, m.sources.firstWhere((s) => '${s.n}' == href.substring(7)));
              if (href.startsWith('https://') || href.startsWith('http://')) unawaited(ref.read(deviceProvider).openUrl(href));
            },
          ),
        if (note != null)
          Padding(
            padding: const EdgeInsets.only(top: 8),
            child: Text(note, style: TextStyle(color: m.status == 'failed' ? scheme.error : scheme.onSurfaceVariant)),
          ),
        if (m.running && m.content.isNotEmpty) SpeakButton(chatId: chatId, messageId: m.id),
        if (!m.running) ...[
          if (m.searchQuery.isNotEmpty)
            Padding(
              padding: const EdgeInsets.only(top: 8),
              child: Text(t(m.searchQuery.startsWith('http') ? 'web.opened' : 'web.sent', {'query': m.searchQuery}), style: theme.textTheme.bodySmall),
            ),
          if (m.flagged.isNotEmpty)
            ExpansionTile(
              tilePadding: EdgeInsets.zero,
              leading: Icon(Icons.warning_amber_outlined, color: scheme.error),
              title: Text(t('flagged.title', {'count': '${m.flagged.length}'}), style: theme.textTheme.bodyMedium),
              expandedCrossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(t('flagged.help'), style: theme.textTheme.bodySmall),
                for (final f in m.flagged) Padding(padding: const EdgeInsets.only(top: 8), child: SelectableText('${f.place}\n${f.text}')),
              ],
            ),
          for (final s in citedSources(m))
            InkWell(
              onTap: () => _showSource(context, ref, s),
              child: Padding(
                padding: const EdgeInsets.symmetric(vertical: 6),
                child: Text('${s.n}. ${s.name}, ${s.label}', style: TextStyle(color: scheme.secondary)),
              ),
            ),
          Row(
            children: [
              if (m.content.isNotEmpty) button(t('chat.copy'), Icons.copy_outlined, () => unawaited(Clipboard.setData(ClipboardData(text: m.content)))),
              if (m.content.isNotEmpty) SpeakButton(chatId: chatId, messageId: m.id),
              if (last)
                button(
                  t('answer.regenerate'),
                  Icons.refresh,
                  busy
                      ? null
                      : () => unawaited(
                          act(() => ref.read(apiProvider).post('/chats/$chatId/messages/${m.id}/regenerate', {'model': ref.read(choicesProvider.notifier).modelFor(ref.read(libraryProvider))})),
                        ),
                ),
              ...branches,
              const Spacer(),
              Text(m.model, style: theme.textTheme.bodySmall),
            ],
          ),
        ],
      ],
    );
  }

  void _showSource(BuildContext context, WidgetRef ref, Source s) => unawaited(
    showModalBottomSheet<void>(
      context: context,
      showDragHandle: true,
      isScrollControlled: true,
      builder: (context) => SafeArea(
        child: ConstrainedBox(
          constraints: BoxConstraints(maxHeight: MediaQuery.sizeOf(context).height * 0.7),
          child: ListView(
            shrinkWrap: true,
            padding: const EdgeInsets.fromLTRB(20, 0, 20, 20),
            children: [
              Text('${s.name}, ${s.label}', style: Theme.of(context).textTheme.titleMedium),
              const SizedBox(height: 12),
              SelectableText(s.text),
              if (s.url.isNotEmpty)
                Align(
                  alignment: Alignment.centerLeft,
                  child: TextButton(onPressed: () => unawaited(ref.read(deviceProvider).openUrl(s.url)), child: Text(t('web.open'))),
                ),
            ],
          ),
        ),
      ),
    ),
  );
}

import 'dart:async';
import 'dart:convert';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../models.dart';
import '../state.dart';
import '../strings.dart';
import 'home.dart';

String toolName(String name) => textOr('tool.$name', name.replaceFirst('__', ': '));

/// Girdinin okunur hali: tek alan varsa yalnızca değeri, çoksa "ad: değer" satırları.
String describeArguments(Json args) {
  String show(Object? v) => v is String ? v : jsonEncode(v);
  return args.length == 1 ? show(args.values.first) : args.entries.map((e) => '${e.key}: ${show(e.value)}').join('\n');
}

/// Cevap yazılırken çağrılan araçlar; onay bekleyen çağrı düğmeleriyle görünür.
class CallsView extends ConsumerWidget {
  const CallsView(this.message, {super.key});
  final Message message;

  @override
  Widget build(BuildContext context, WidgetRef ref) => Column(
    crossAxisAlignment: CrossAxisAlignment.stretch,
    children: [
      for (final c in message.calls) ...[
        if (c.status == 'waiting' && message.running && message.runId != null) ApprovalCard(key: ValueKey(c.id), call: c, runId: message.runId!) else _Entry(c),
        for (final p in c.pictures)
          Padding(
            padding: const EdgeInsets.only(bottom: 8),
            child: ClipRRect(
              borderRadius: BorderRadius.circular(8),
              child: Image.network(
                '${ref.read(apiProvider).uri('/call-files/${p.id}')}',
                headers: ref.read(apiProvider).headers,
                semanticLabel: p.name,
                errorBuilder: (_, _, _) => const Icon(Icons.broken_image_outlined),
              ),
            ),
          ),
      ],
    ],
  );
}

class _Entry extends StatelessWidget {
  const _Entry(this.call);
  final ToolCall call;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context), input = describeArguments(call.arguments);
    final bad = call.status == 'failed' || call.status == 'denied';
    return InkWell(
      onTap: () => unawaited(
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
                  Text(toolName(call.name), style: theme.textTheme.titleMedium),
                  if (input.isNotEmpty) ...[const SizedBox(height: 12), SelectableText(input)],
                  if (call.result.isNotEmpty) ...[const Divider(height: 32), SelectableText(call.result)],
                ],
              ),
            ),
          ),
        ),
      ),
      child: Padding(
        padding: const EdgeInsets.symmetric(vertical: 6),
        child: Row(
          children: [
            Text(toolName(call.name), style: theme.textTheme.bodyMedium?.copyWith(fontWeight: FontWeight.w600)),
            const SizedBox(width: 8),
            Expanded(child: Text(input.replaceAll('\n', ' '), maxLines: 1, overflow: TextOverflow.ellipsis)),
            const SizedBox(width: 8),
            Text(t('calls.${call.status}'), style: TextStyle(color: bad ? theme.colorScheme.error : theme.colorScheme.onSurfaceVariant)),
          ],
        ),
      ),
    );
  }
}

class ApprovalCard extends ConsumerStatefulWidget {
  const ApprovalCard({super.key, required this.call, required this.runId});
  final ToolCall call;
  final String runId;
  @override
  ConsumerState<ApprovalCard> createState() => _ApprovalCardState();
}

class _ApprovalCardState extends ConsumerState<ApprovalCard> {
  bool _busy = false;

  Future<void> _decide(String decision) async {
    setState(() => _busy = true);
    final done = await attempt(context, () => ref.read(apiProvider).post('/runs/${widget.runId}/calls/${widget.call.id}', {'decision': decision}));
    if (mounted && !done) setState(() => _busy = false);
  }

  @override
  Widget build(BuildContext context) {
    final c = widget.call, theme = Theme.of(context), scheme = theme.colorScheme;
    final input = describeArguments(c.arguments);
    return Semantics(
      container: true,
      liveRegion: true,
      child: Container(
        margin: const EdgeInsets.symmetric(vertical: 8),
        padding: const EdgeInsets.all(16),
        decoration: BoxDecoration(
          border: Border.all(color: scheme.primary, width: 1.5),
          borderRadius: BorderRadius.circular(10),
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text(t('approval.title', {'tool': toolName(c.name)}), style: theme.textTheme.titleMedium),
            Text(t('level.${c.level}')),
            if (input.isNotEmpty)
              Container(
                width: double.infinity,
                constraints: const BoxConstraints(maxHeight: 220),
                margin: const EdgeInsets.symmetric(vertical: 10),
                padding: const EdgeInsets.all(12),
                decoration: BoxDecoration(color: scheme.surfaceContainerHighest, borderRadius: BorderRadius.circular(8)),
                child: SingleChildScrollView(child: SelectableText(input)),
              ),
            if (c.level == 'network' && !c.canRemember) Text(t('approval.private'), style: TextStyle(color: scheme.onSurfaceVariant)),
            const SizedBox(height: 8),
            Wrap(
              spacing: 8,
              children: [
                FilledButton(onPressed: _busy ? null : () => unawaited(_decide('once')), child: Text(t('approval.once'))),
                if (c.canRemember) TextButton(onPressed: _busy ? null : () => unawaited(_decide('chat')), child: Text(t('approval.chat'))),
                TextButton(onPressed: _busy ? null : () => unawaited(_decide('deny')), child: Text(t('approval.deny'))),
              ],
            ),
          ],
        ),
      ),
    );
  }
}

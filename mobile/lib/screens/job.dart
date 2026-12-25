import 'dart:async';

import 'package:flutter_markdown_plus/flutter_markdown_plus.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../models.dart';
import '../state.dart';
import '../strings.dart';
import 'conversation.dart';
import 'home.dart';

/// Görevin planı, ilerlemesi ve kullanıcıdan beklediği karar.
class JobCard extends ConsumerStatefulWidget {
  const JobCard({super.key, required this.job, required this.chatId});
  final Job job;
  final String chatId;
  @override
  ConsumerState<JobCard> createState() => _JobCardState();
}

class _JobCardState extends ConsumerState<JobCard> {
  bool _busy = false;

  Future<void> _decide(String action) async {
    setState(() => _busy = true);
    await attempt(context, () async {
      await ref.read(apiProvider).post('/jobs/${widget.job.id}', {'action': action});
      await ref.read(conversationProvider(widget.chatId).notifier).reload();
    });
    if (mounted) setState(() => _busy = false);
  }

  Future<void> _report(String id) => attempt(context, () async {
    final artifact = ((await ref.read(apiProvider).get('/artifacts/$id'))['artifact'] as Map).cast<String, dynamic>();
    if (!mounted) return;
    unawaited(
      Navigator.of(context).push(
        MaterialPageRoute<void>(
          builder: (context) => Scaffold(
            appBar: AppBar(title: Text(artifact['title'] as String)),
            body: Markdown(
              data: artifact['content'] as String,
              selectable: true,
              styleSheet: markdownStyle(Theme.of(context)),
              imageBuilder: (uri, _, alt) => Text(alt ?? '$uri'),
              onTapLink: (_, href, _) {
                if (href != null && (href.startsWith('https://') || href.startsWith('http://'))) unawaited(ref.read(deviceProvider).openUrl(href));
              },
            ),
          ),
        ),
      ),
    );
  });

  static String _at(int ms) {
    final d = DateTime.fromMillisecondsSinceEpoch(ms);
    String two(int n) => '$n'.padLeft(2, '0');
    return '${two(d.day)}.${two(d.month)}.${d.year} ${two(d.hour)}:${two(d.minute)}';
  }

  @override
  Widget build(BuildContext context) {
    final j = widget.job, theme = Theme.of(context), scheme = theme.colorScheme;
    final asking = j.stopped || j.status == 'waiting_plan';
    final quiet = theme.textTheme.bodySmall?.copyWith(color: scheme.onSurfaceVariant);
    VoidCallback? on(String action) => _busy ? null : () => unawaited(_decide(action));
    return Semantics(
      container: true,
      liveRegion: true,
      child: Container(
        margin: const EdgeInsets.only(top: 16),
        padding: const EdgeInsets.all(16),
        decoration: BoxDecoration(
          border: Border.all(color: asking ? scheme.primary : scheme.outlineVariant, width: 1.5),
          borderRadius: BorderRadius.circular(10),
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text(t('job.${j.status}'), style: theme.textTheme.titleMedium),
            if (j.dueAt != null) Text(t('job.late', {'due': _at(j.dueAt!), 'started': _at(j.createdAt)})),
            if (j.status == 'failed') Text(errorText(j.reason)),
            if (j.status == 'paused') Text(t('job.reason.${j.reason}', {'minutes': '${j.limitMinutes}', 'calls': '${j.limitCalls}'})),
            if (j.research && j.status == 'waiting_plan') Text(t('research.queries')),
            const SizedBox(height: 8),
            for (final (i, s) in j.steps.indexed)
              Padding(
                padding: const EdgeInsets.symmetric(vertical: 3),
                child: Row(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    SizedBox(width: 24, child: Text('${i + 1}.')),
                    Expanded(child: Text(s.title)),
                    if (s.status != 'pending') Text(t('job.step.${s.status}'), style: quiet),
                  ],
                ),
              ),
            if (j.steps.isNotEmpty && j.status != 'waiting_plan')
              Padding(
                padding: const EdgeInsets.only(top: 8),
                child: Text(
                  t(j.research ? 'research.spent' : 'job.spent', {
                    'minutes': '${(j.spentMs / 60000).round()}',
                    'limitMinutes': '${j.limitMinutes}',
                    'calls': '${j.calls}',
                    'limitCalls': '${j.limitCalls}',
                  }),
                  style: quiet,
                ),
              ),
            if (j.checked != null) ...[
              const SizedBox(height: 8),
              Text(j.checked == 0 ? t('job.noSources') : t('job.review', {'checked': '${j.checked}', 'good': '${j.checked! - j.weak.length}'}), style: quiet),
              for (final w in j.weak) Text('• $w', style: quiet),
            ],
            if (j.artifactId != null)
              Padding(
                padding: const EdgeInsets.only(top: 8),
                child: FilledButton(onPressed: () => unawaited(_report(j.artifactId!)), child: Text(t('research.open'))),
              ),
            if (!j.over) ...[
              const SizedBox(height: 8),
              Wrap(
                spacing: 8,
                children: [
                  if (j.status == 'waiting_plan') FilledButton(onPressed: on('approve'), child: Text(t('job.approve'))),
                  if (j.stopped) FilledButton(onPressed: on('continue'), child: Text(t(j.status == 'failed' ? 'job.retry' : 'job.continue'))),
                  if (j.stopped && j.steps.any((s) => s.status == 'done')) TextButton(onPressed: on('finish'), child: Text(t('job.finish'))),
                  TextButton(onPressed: on('cancel'), child: Text(t('job.cancel'))),
                ],
              ),
            ],
          ],
        ),
      ),
    );
  }
}

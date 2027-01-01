import 'dart:async';
import 'dart:convert';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../api.dart';
import '../models.dart';
import '../speaker.dart';
import '../state.dart';
import '../strings.dart';
import 'composer.dart';
import 'forms.dart';
import 'home.dart';

/// Ders notundan kart, soru ve özet hazırlatır; hazır setleri listeler.
class StudyScreen extends ConsumerStatefulWidget {
  const StudyScreen({super.key});
  @override
  ConsumerState<StudyScreen> createState() => _StudyScreenState();
}

class _StudyScreenState extends ConsumerState<StudyScreen> {
  List<Study> _sets = const [];
  ({String id, String name})? _note;
  String _kind = 'cards';
  final _count = TextEditingController(text: '10');
  bool _busy = false;

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addPostFrameCallback((_) => unawaited(_load()));
  }

  @override
  void dispose() {
    _count.dispose();
    super.dispose();
  }

  Future<void> _load() => attempt(context, () async {
    final sets = studiesOf(await ref.read(apiProvider).get('/studies'));
    if (mounted) setState(() => _sets = sets);
  });

  Future<void> _work(Future<void> Function() action) async {
    setState(() => _busy = true);
    await attempt(context, action);
    if (mounted) setState(() => _busy = false);
  }

  Future<void> _pickNote() => _work(() async {
    final picked = (await ref.read(deviceProvider).pickFiles()).firstOrNull;
    if (picked == null) return;
    if (picked.isImage || picked.isAudio) throw ApiException('file_unsupported');
    if (picked.bytes.length > maxFileBytes) throw ApiException('file_too_big');
    final reply = await ref.read(apiProvider).call('POST', '/files', {'name': picked.name, 'data': base64Encode(picked.bytes)}, const Duration(minutes: 2));
    if (mounted) setState(() => _note = (id: (reply['file'] as Map)['id'] as String, name: picked.name));
  });

  Future<void> _open(String id) async {
    await openPage<void>(context, StudySetScreen(id));
    if (mounted) await _load();
  }

  @override
  Widget build(BuildContext context) {
    final model = ref.read(choicesProvider.notifier).modelFor(ref.watch(libraryProvider)), note = _note, theme = Theme.of(context);
    ref.watch(choicesProvider);
    return FormPage(
      title: t('study.title'),
      children: [
        Text(t('study.lead')),
        if (_sets.isNotEmpty) ...[
          Text(t('study.sets'), style: theme.textTheme.titleMedium),
          for (final s in _sets)
            ListTile(
              contentPadding: EdgeInsets.zero,
              title: Text(s.fileName),
              subtitle: Text(
                '${t('study.kind.${s.kind}')}\n${s.running
                    ? t('study.running', {'n': '${s.count}', 'wanted': '${s.wanted}'})
                    : s.due > 0
                    ? t('study.due', {'n': '${s.due}'})
                    : t('study.size', {'n': '${s.count}'})}',
              ),
              trailing: const Icon(Icons.chevron_right),
              onTap: () => unawaited(_open(s.id)),
            ),
          const Divider(),
        ],
        Text(note?.name ?? t('study.noNote')),
        OutlinedButton.icon(onPressed: _busy ? null : () => unawaited(_pickNote()), icon: const Icon(Icons.attach_file), label: Text(t(note == null ? 'study.note' : 'study.otherNote'))),
        Pick(
          label: t('study.kind'),
          value: _kind,
          options: [
            for (final k in const ['cards', 'questions', 'summary']) (t('study.kind.$k'), k),
          ],
          onChanged: (v) => setState(() => _kind = v),
        ),
        NumberField(label: t(_kind == 'summary' ? 'study.sentences' : 'study.count'), controller: _count),
        const ModelPick(),
        FilledButton(
          onPressed: _busy || note == null || model.isEmpty
              ? null
              : () => unawaited(
                  _work(() async {
                    final reply = await ref.read(apiProvider).post('/studies', {'fileId': note.id, 'kind': _kind, 'model': model, 'count': int.tryParse(_count.text) ?? 0});
                    if (mounted) unawaited(_open((reply['study'] as Map)['id'] as String));
                  }),
                ),
          child: Text(t('study.start')),
        ),
      ],
    );
  }
}

/// Setin tekrarı, özeti ve bütün maddeleri.
class StudySetScreen extends ConsumerStatefulWidget {
  const StudySetScreen(this.id, {super.key});
  final String id;
  @override
  ConsumerState<StudySetScreen> createState() => _StudySetScreenState();
}

class _StudySetScreenState extends ConsumerState<StudySetScreen> {
  Study? _study;
  List<StudyItem> _items = const [];
  List<int>? _queue; // tekrar sırası; null: henüz kurulmadı
  bool _shown = false, _busy = false;
  String? _picked;
  Timer? _again;
  late final Speaker _speaker;

  @override
  void initState() {
    super.initState();
    _speaker = ref.read(speakerProvider.notifier);
    WidgetsBinding.instance.addPostFrameCallback((_) => unawaited(attempt(context, _load)));
  }

  @override
  void dispose() {
    _again?.cancel();
    scheduleMicrotask(() => _speaker.leave(widget.id));
    super.dispose();
  }

  Future<void> _load() async {
    final reply = await ref.read(apiProvider).get('/studies/${widget.id}');
    if (!mounted) return;
    final study = Study((reply['study'] as Map).cast<String, dynamic>()), items = studyItemsOf(reply);
    setState(() {
      _study = study;
      _items = items;
      if (!study.running && study.kind != 'summary') {
        final now = DateTime.now().millisecondsSinceEpoch;
        _queue ??= [
          for (final i in items)
            if (i.dueAt <= now) i.n,
        ];
      }
    });
    _again?.cancel();
    if (study.running) _again = Timer(const Duration(milliseconds: 1500), () => unawaited(_poll()));
  }

  /// Hazırlanırken sorar; bağlantı koparsa seyrek seyrek sürdürür.
  Future<void> _poll() async {
    try {
      await _load();
    } on ApiException {
      if (mounted) _again = Timer(const Duration(seconds: 5), () => unawaited(_poll()));
    }
  }

  Future<void> _answer(StudyItem item, bool known) async {
    setState(() => _busy = true);
    final saved = await attempt(context, () => ref.read(apiProvider).post('/studies/${widget.id}/items/${item.n}/review', {'known': known}));
    if (!mounted) return;
    setState(() {
      _busy = false;
      if (!saved) return;
      // Bilinmeyen sona eklenir, aynı oturumda yeniden sorulur.
      _queue = [..._queue!.skip(1), if (!known) item.n];
      _shown = false;
      _picked = null;
    });
  }

  /// Alıntıyı notun o bölümünde işaretli gösterir.
  Future<void> _source(StudyItem item) => attempt(context, () async {
    final reply = await ref.read(apiProvider).get('/files/${_study!.fileId}');
    final parts = reply['parts'] as List? ?? const [];
    final text = item.part < parts.length ? (parts[item.part] as Map)['text'] as String : item.quote;
    if (!mounted) return;
    final at = text.indexOf(item.quote), theme = Theme.of(context);
    unawaited(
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
                Text('${_study!.fileName}, ${item.label}', style: theme.textTheme.titleMedium),
                const SizedBox(height: 12),
                SelectableText.rich(
                  TextSpan(
                    children: at < 0
                        ? [TextSpan(text: text)]
                        : [
                            TextSpan(text: text.substring(0, at)),
                            TextSpan(
                              text: item.quote,
                              style: TextStyle(backgroundColor: theme.colorScheme.secondaryContainer, fontWeight: FontWeight.w600),
                            ),
                            TextSpan(text: text.substring(at + item.quote.length)),
                          ],
                  ),
                ),
              ],
            ),
          ),
        ),
      ),
    );
  });

  Widget _quote(StudyItem item) => Column(
    crossAxisAlignment: CrossAxisAlignment.start,
    children: [
      Text('“${item.quote}”', style: const TextStyle(fontStyle: FontStyle.italic)),
      TextButton(onPressed: () => unawaited(_source(item)), child: Text(t('study.place', {'label': item.label}))),
    ],
  );

  List<Widget> _session(StudyItem item) {
    final theme = Theme.of(context), scheme = theme.colorScheme, open = _shown || _picked != null, right = _picked == item.answer;
    return [
      Text(t('study.left', {'n': '${_queue!.length}'}), style: theme.textTheme.bodySmall),
      Text(item.question, style: theme.textTheme.titleLarge),
      for (final o in item.options)
        OutlinedButton(
          style: OutlinedButton.styleFrom(
            disabledForegroundColor: scheme.onSurface,
            backgroundColor: !open
                ? null
                : o == item.answer
                ? scheme.secondaryContainer
                : o == _picked
                ? scheme.errorContainer
                : null,
          ),
          onPressed: open ? null : () => setState(() => _picked = o),
          child: Align(alignment: Alignment.centerLeft, child: Text(o)),
        ),
      if (open) ...[
        Semantics(liveRegion: true, child: Text(item.options.isEmpty ? item.answer : t(right ? 'study.correct' : 'study.incorrect', {'answer': item.answer}), style: theme.textTheme.titleMedium)),
        _quote(item),
      ],
      if (!open && item.options.isEmpty) FilledButton(onPressed: () => setState(() => _shown = true), child: Text(t('study.show'))),
      if (open && item.options.isNotEmpty) FilledButton(onPressed: _busy ? null : () => unawaited(_answer(item, right)), child: Text(t('study.next'))),
      if (open && item.options.isEmpty)
        Row(
          spacing: 12,
          children: [
            Expanded(
              child: FilledButton(onPressed: _busy ? null : () => unawaited(_answer(item, true)), child: Text(t('study.known'))),
            ),
            Expanded(
              child: OutlinedButton(onPressed: _busy ? null : () => unawaited(_answer(item, false)), child: Text(t('study.unknown'))),
            ),
          ],
        ),
    ];
  }

  @override
  Widget build(BuildContext context) {
    final x = _study;
    if (x == null) return FormPage(title: t('study.title'), children: [Text(t('chat.loading'))]);
    final api = ref.read(apiProvider), summary = x.kind == 'summary', due = _queue?.firstOrNull;
    final item = _items.where((i) => i.n == due).firstOrNull, speaking = ref.watch(speakerProvider) == x.id;
    return FormPage(
      title: x.fileName,
      children: [
        Text(t('study.kind.${x.kind}')),
        if (x.running) ...[
          Semantics(liveRegion: true, child: Text(t('study.running', {'n': '${_items.length}', 'wanted': '${x.wanted}'}))),
          OutlinedButton(
            onPressed: () => unawaited(
              attempt(context, () async {
                await api.post('/studies/${x.id}/cancel');
                await _load();
              }),
            ),
            child: Text(t('composer.stop')),
          ),
        ],
        if (x.status == 'cancelled' || x.status == 'interrupted') Text(t('study.stopped')),
        if (x.status == 'failed') Text(errorText(x.errorCode), style: TextStyle(color: Theme.of(context).colorScheme.error)),
        if (!x.running && x.dropped > 0 && _items.isNotEmpty) Text(t('study.dropped', {'n': '${x.dropped}'})),
        if (item != null) ..._session(item) else if (!x.running && !summary && _items.isNotEmpty) Text(t('study.finished')),
        if (summary) ...[
          if (!x.running && _items.isNotEmpty)
            ref.watch(libraryProvider.select((l) => l.canSpeak))
                ? FilledButton.icon(
                    onPressed: () => unawaited(speaking ? _speaker.stop() : attempt(context, () => _speaker.play(x.id, (n) => api.sound('/studies/${x.id}/speech?n=$n')))),
                    icon: Icon(speaking ? Icons.stop : Icons.volume_up_outlined),
                    label: Text(t(speaking ? 'voice.stop' : 'voice.read')),
                  )
                : Text(t('study.noVoice')),
          for (final i in _items) ExpansionTile(tilePadding: EdgeInsets.zero, title: Text(i.answer), children: [_quote(i)]),
        ],
        if (!x.running && !summary && _items.isNotEmpty)
          ExpansionTile(
            tilePadding: EdgeInsets.zero,
            title: Text(t('study.list', {'n': '${_items.length}'})),
            children: [for (final i in _items) ListTile(contentPadding: EdgeInsets.zero, title: Text(i.question), subtitle: Text(i.answer), onTap: () => unawaited(_source(i)))],
          ),
        Wrap(
          spacing: 8,
          children: [
            if (!x.running && _items.isNotEmpty)
              TextButton.icon(onPressed: () => unawaited(saveDocument(context, ref, '/studies/${x.id}/export', slides: false)), icon: const Icon(Icons.download_outlined), label: Text(t('export.as'))),
            TextButton(
              onPressed: () async {
                if (!await confirm(context, t('study.confirm'), t('models.delete')) || !context.mounted) return;
                final navigator = Navigator.of(context);
                if (await attempt(context, () => api.call('DELETE', '/studies/${x.id}', const <String, dynamic>{}))) navigator.pop();
              },
              child: Text(t('models.delete')),
            ),
          ],
        ),
      ],
    );
  }
}

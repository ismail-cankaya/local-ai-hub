import 'dart:async';
import 'dart:convert';

import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../api.dart';
import '../device.dart';
import '../models.dart';
import '../state.dart';
import '../strings.dart';
import 'home.dart';
import 'talk.dart';

const maxImages = 4, maxFiles = 5, maxFileBytes = 25 * 1024 * 1024;

class Composer extends ConsumerStatefulWidget {
  const Composer({super.key, required this.chatId});
  final String? chatId;
  @override
  ConsumerState<Composer> createState() => _ComposerState();
}

class _ComposerState extends ConsumerState<Composer> {
  final _text = TextEditingController();
  final _added = <Attachment>[];
  final _focus = FocusNode();
  late final _device = ref.read(deviceProvider);
  int? _seconds; // kayıt sürerken geçen süre
  Timer? _clock;
  bool _transcribing = false;
  bool _busy = false, _web = false, _shared = false;

  @override
  void initState() {
    super.initState();
    if (widget.chatId == null) ref.listenManual(draftProvider, fireImmediately: true, (_, draft) => draft == null ? null : Future.microtask(() => _take(draft)));
  }

  static final _link = RegExp(r'https?://\S');

  /// Paylaşılan içeriği soruya hazırlar.
  Future<void> _take(Draft draft) async {
    if (!mounted) return;
    ref.read(draftProvider.notifier).set(null);
    setState(() {
      _text.text = draft.text;
      _shared = draft.text.isNotEmpty || draft.files.isNotEmpty;
      _web = _link.hasMatch(draft.text);
    });
    if (draft.camera) return _add(ref.read(deviceProvider).takePhoto);
    if (draft.files.isNotEmpty) await _add(() async => draft.files);
    if (!_shared) _focus.requestFocus();
  }

  Future<void> _quick(String prompt) async {
    _text.text = _text.text.trim().isEmpty ? prompt : '$prompt\n\n${_text.text.trim()}';
    await _send();
  }

  @override
  void dispose() {
    _clock?.cancel();
    if (_seconds != null) unawaited(_device.discard());
    _text.dispose();
    _focus.dispose();
    super.dispose();
  }

  Future<void> _add(Future<List<PickedFile>> Function() pick) async {
    setState(() => _busy = true);
    await attempt(context, () async {
      for (final f in await pick()) {
        final same = _added.where((a) => a.isImage == f.isImage).length;
        if (same >= (f.isImage ? maxImages : maxFiles)) throw ApiException(f.isImage ? 'too_many_images' : 'too_many_files');
        final api = ref.read(apiProvider);
        var (name, bytes) = (f.name, f.bytes);
        if (f.isAudio) {
          if (f.type == 'audio/long') throw ApiException('audio_too_long');
          if (bytes.isEmpty) throw ApiException('bad_audio');
          final text = await api.transcribe(bytes);
          if (text.isEmpty) throw ApiException('no_speech');
          (name, bytes) = ('${f.name}.txt', utf8.encode(text));
        }
        if (bytes.length > maxFileBytes) throw ApiException('file_too_big');
        final body = {'name': name, 'data': base64Encode(bytes)};
        final reply = await api.call('POST', f.isImage ? '/images' : '/files', body, const Duration(minutes: 2));
        final item = (reply[f.isImage ? 'image' : 'file'] as Map).cast<String, dynamic>();
        if (mounted) setState(() => _added.add(Attachment({...item, 'name': name}, isImage: f.isImage)));
      }
    });
    if (mounted) setState(() => _busy = false);
  }

  Future<void> _record() async {
    await attempt(context, () async {
      if (!await _device.record()) throw ApiException('no_microphone_phone');
      if (!mounted) return unawaited(_device.discard());
      setState(() => _seconds = 0);
      _clock = Timer.periodic(const Duration(seconds: 1), (_) => setState(() => _seconds = _seconds! + 1));
    });
  }

  void _stopClock() {
    _clock?.cancel();
    setState(() => _seconds = null);
  }

  Future<void> _transcribe() async {
    _stopClock();
    setState(() => _transcribing = true);
    await attempt(context, () async {
      final wav = await _device.recorded().onError<PlatformException>((_, _) => throw ApiException('bad_audio'));
      final heard = await ref.read(apiProvider).transcribe(wav);
      if (heard.isEmpty) throw ApiException('no_speech');
      if (mounted) _text.text = _text.text.trim().isEmpty ? heard : '${_text.text.trimRight()} $heard';
    });
    if (mounted) setState(() => _transcribing = false);
  }

  String _skill = ''; // yalnızca bu soruya
  bool? _tools; // boşsa sohbetin son sorusu nasılsa öyle sürer

  bool get _canUseTools => ref.read(libraryProvider).toolModels.contains(ref.read(choicesProvider.notifier).modelFor(ref.read(libraryProvider)));

  bool get _useTools {
    final id = widget.chatId;
    final last = id == null ? null : ref.read(conversationProvider(id)).messages?.where((m) => m.role == 'user').lastOrNull;
    return _canUseTools && (_tools ?? last?.tools ?? false);
  }

  bool get _canUseWeb => !ref.read(libraryProvider).limited && (ref.read(libraryProvider).canSearch || _link.hasMatch(_text.text));

  Future<void> _send() async {
    final text = _text.text.trim();
    if (text.isEmpty || _busy) return;
    setState(() => _busy = true);
    final opened = ref.read(openChatProvider.notifier);
    final sent = await attempt(context, () async {
      final id = await sendQuestion(
        ref.read,
        widget.chatId,
        text,
        images: [
          for (final a in _added)
            if (a.isImage) a.id,
        ],
        files: [
          for (final a in _added)
            if (!a.isImage) a.id,
        ],
        web: _web && _canUseWeb,
        tools: _useTools,
        skill: _skill,
      );
      if (widget.chatId == null) {
        opened.open(id);
      } else {
        await ref.read(conversationProvider(id).notifier).reload();
      }
      unawaited(ref.read(libraryProvider.notifier).refresh().onError<ApiException>((_, _) {}));
    });
    if (!mounted) return;
    setState(() {
      _busy = false;
      if (!sent) return;
      _text.clear();
      _added.clear();
      _web = _shared = false;
      _skill = '';
    });
  }

  Future<void> _attach() async {
    final device = ref.read(deviceProvider);
    final pick = await showModalBottomSheet<Future<List<PickedFile>> Function()>(
      context: context,
      showDragHandle: true,
      builder: (context) => SafeArea(
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            ListTile(leading: const Icon(Icons.attach_file), title: Text(t('add.file')), onTap: () => Navigator.pop(context, device.pickFiles)),
            ListTile(leading: const Icon(Icons.photo_camera_outlined), title: Text(t('add.photo')), onTap: () => Navigator.pop(context, device.takePhoto)),
          ],
        ),
      ),
    );
    if (pick != null) await _add(pick);
  }

  @override
  Widget build(BuildContext context) {
    final library = ref.watch(libraryProvider), choices = ref.watch(choicesProvider);
    final notifier = ref.read(choicesProvider.notifier);
    final id = widget.chatId;
    final runId = id == null ? null : ref.watch(conversationProvider(id)).runId;
    final model = notifier.modelFor(library), scheme = Theme.of(context).colorScheme;

    final score = library.toolScores[model];
    final toolWarning = score == null
        ? t('tools.unmeasured')
        : score.$1 / score.$2 < 0.8
        ? t('tools.weak', {'passed': '${score.$1}', 'total': '${score.$2}'})
        : null;

    Widget choice(String label, String none, List<Named> list, String current, Choices Function(String) next) =>
        _Choice(label: label, value: list.where((x) => x.id == current).firstOrNull?.name ?? none, options: [(none, ''), for (final x in list) (x.name, x.id)], onPick: (v) => notifier.set(next(v)));
    return Material(
      color: scheme.surfaceContainerLowest,
      elevation: 3,
      child: Padding(
        padding: const EdgeInsets.fromLTRB(12, 8, 12, 8),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            if (_added.isNotEmpty)
              Wrap(
                spacing: 8,
                children: [
                  for (final a in _added)
                    InputChip(
                      avatar: Icon(a.isImage ? Icons.image_outlined : Icons.description_outlined, size: 18),
                      label: Text(a.name),
                      deleteButtonTooltipMessage: t('add.remove'),
                      onDeleted: () => setState(() => _added.remove(a)),
                    ),
                ],
              ),
            if (_shared)
              Wrap(
                spacing: 8,
                children: [
                  for (final key in const ['quick.summary', 'quick.explain', 'quick.translate'])
                    ActionChip(label: Text(t(key)), onPressed: _busy || model.isEmpty ? null : () => unawaited(_quick(t('$key.prompt')))),
                ],
              ),
            TextField(
              controller: _text,
              focusNode: _focus,
              minLines: 1,
              maxLines: 6,
              textCapitalization: TextCapitalization.sentences,
              onChanged: (_) => setState(() {}),
              decoration: InputDecoration(hintText: t('composer.placeholder'), border: InputBorder.none, isDense: true),
            ),
            if (_useTools && toolWarning != null) Text(toolWarning, style: Theme.of(context).textTheme.bodySmall),
            if (_seconds case final s?)
              Row(
                children: [
                  Icon(Icons.mic, color: scheme.error),
                  const SizedBox(width: 8),
                  Expanded(child: Text(t('speech.listening', {'time': '${s ~/ 60}:${'${s % 60}'.padLeft(2, '0')}'}))),
                  TextButton(
                    onPressed: () {
                      _stopClock();
                      unawaited(_device.discard());
                    },
                    child: Text(t('speech.cancel')),
                  ),
                  FilledButton(onPressed: _transcribe, child: Text(t('speech.finish'))),
                ],
              )
            else
              Row(
                children: [
                  IconButton(tooltip: t('add.title'), icon: const Icon(Icons.add), onPressed: _busy ? null : _attach),
                  Expanded(
                    child: SingleChildScrollView(
                      scrollDirection: Axis.horizontal,
                      child: Row(
                        spacing: 8,
                        children: [
                          if (_canUseWeb) FilterChip(label: Text(t(_link.hasMatch(_text.text) ? 'web.link' : 'web.ask')), selected: _web, onSelected: (v) => setState(() => _web = v)),
                          if (_canUseTools) FilterChip(label: Text(t('tools.use')), tooltip: t('tools.help'), selected: _useTools, onSelected: (v) => setState(() => _tools = v)),
                          _Choice(
                            label: t('composer.model'),
                            value: model.isEmpty ? t('composer.noModel') : model,
                            options: [for (final m in library.models) (m, m)],
                            onPick: (v) => notifier.set(choices.copyWith(model: v)),
                          ),
                          if (library.skills.isNotEmpty)
                            _Choice(
                              label: t('composer.skill'),
                              value: library.skills.where((s) => s.id == _skill).firstOrNull?.name ?? t('composer.noSkill'),
                              options: [(t('composer.noSkill'), ''), for (final s in library.skills) (s.name, s.id)],
                              onPick: (v) => setState(() => _skill = v),
                            ),
                          if (id == null) ...[
                            if (library.projects.isNotEmpty) choice(t('composer.project'), t('composer.noProject'), library.projects, choices.projectId, (v) => choices.copyWith(projectId: v)),
                            if (library.assistants.isNotEmpty)
                              choice(t('composer.assistant'), t('composer.noAssistant'), library.assistants, choices.assistantId, (v) => choices.copyWith(assistantId: v)),
                            if (library.collections.isNotEmpty)
                              choice(t('composer.collection'), t('composer.noCollection'), library.collections, choices.collectionId, (v) => choices.copyWith(collectionId: v)),
                            FilterChip(
                              label: Text(t('memory.off')),
                              selected: choices.memoryOff,
                              onSelected: (v) => notifier.set(choices.copyWith(memoryOff: v)),
                            ),
                          ],
                        ],
                      ),
                    ),
                  ),
                  const SizedBox(width: 8),
                  if (_transcribing)
                    Padding(
                      padding: const EdgeInsets.all(12),
                      child: SizedBox.square(dimension: 24, child: CircularProgressIndicator(strokeWidth: 3, semanticsLabel: t('speech.transcribing'))),
                    )
                  else if (library.canDictate && ref.watch(liveProvider))
                    IconButton(tooltip: t('speech.dictate'), icon: const Icon(Icons.mic_none), onPressed: _busy ? null : _record),
                  if (library.canDictate && library.canSpeak && ref.watch(liveProvider) && runId == null && !_busy && !_transcribing && model.isNotEmpty && _text.text.trim().isEmpty && _added.isEmpty)
                    IconButton(
                      tooltip: t('talk.start'),
                      icon: const Icon(Icons.graphic_eq),
                      onPressed: () => unawaited(attempt(context, () => ref.read(talkProvider.notifier).start(id, tools: _useTools))),
                    ),
                  if (runId != null)
                    IconButton.filled(
                      tooltip: t('composer.stop'),
                      icon: const Icon(Icons.stop),
                      style: IconButton.styleFrom(backgroundColor: scheme.error, foregroundColor: scheme.onError),
                      onPressed: () => unawaited(attempt(context, () => ref.read(apiProvider).post('/runs/$runId/cancel'))),
                    )
                  else
                    IconButton.filled(
                      tooltip: t('composer.send'),
                      icon: const Icon(Icons.arrow_upward),
                      onPressed: _busy || _transcribing || _text.text.trim().isEmpty || model.isEmpty ? null : _send,
                    ),
                ],
              ),
          ],
        ),
      ),
    );
  }
}

/// Seçili değeri gösteren, dokununca seçenekleri açan düğme.
class _Choice extends StatelessWidget {
  const _Choice({required this.label, required this.value, required this.options, required this.onPick});
  final String label, value;
  final List<(String, String)> options;
  final ValueChanged<String> onPick;
  @override
  Widget build(BuildContext context) => PopupMenuButton<String>(
    tooltip: label,
    onSelected: onPick,
    itemBuilder: (_) => [for (final (name, id) in options) PopupMenuItem(value: id, child: Text(name))],
    child: Chip(label: Text(value), deleteIcon: const Icon(Icons.arrow_drop_down, size: 18), onDeleted: null),
  );
}

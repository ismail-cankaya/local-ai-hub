import 'dart:async';
import 'dart:math';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../models.dart';
import '../state.dart';
import '../strings.dart';
import 'forms.dart';
import 'home.dart';

/// Kurulu görevler ve verilen görevler.
class JobsScreen extends ConsumerStatefulWidget {
  const JobsScreen({super.key});
  @override
  ConsumerState<JobsScreen> createState() => _JobsScreenState();
}

class _JobsScreenState extends ConsumerState<JobsScreen> {
  List<Job>? _jobs;
  List<Schedule> _schedules = const [];

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addPostFrameCallback((_) => unawaited(_load()));
  }

  Future<void> _load() => attempt(context, () async {
    final api = ref.read(apiProvider);
    final (jobs, schedules) = await (api.get('/jobs'), api.get('/schedules')).wait;
    if (!mounted) return;
    setState(() {
      _jobs = jobsOf(jobs);
      _schedules = schedulesOf(schedules);
    });
  });

  Future<void> _change(String method, Schedule s, Json body) async {
    await attempt(context, () => ref.read(apiProvider).call(method, '/schedules/${s.id}', body));
    if (mounted) await _load();
  }

  Future<void> _form([Schedule? s]) async {
    if (await openPage<bool>(context, JobForm(schedule: s)) ?? false) await _load();
  }

  static String _when(Schedule s) {
    if (s.kind == 'folder') return t('schedule.onFile', {'folder': s.folder});
    if (s.kind == 'once') return s.nextAt > 0 ? moment(s.nextAt) : t('schedule.over');
    final days = s.weekdays == 127
        ? t('schedule.everyDay')
        : [
            for (final d in const [1, 2, 3, 4, 5, 6, 0])
              if (s.weekdays >> d & 1 == 1) weekdayNames[d],
          ].join(', ');
    return '${t('schedule.weekly', {'days': days, 'time': clock(s.minute)})}${s.enabled && s.nextAt > 0 ? ' ${t('schedule.next', {'at': moment(s.nextAt)})}' : ''}';
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context), jobs = _jobs;
    ref.listen(changedChatProvider, (_, _) => unawaited(_load()));
    Widget heading(String text) => Padding(
      padding: const EdgeInsets.fromLTRB(16, 20, 16, 4),
      child: Text(text, style: theme.textTheme.titleMedium?.copyWith(color: theme.colorScheme.secondary)),
    );
    return Scaffold(
      appBar: AppBar(title: Text(t('jobs.title'))),
      floatingActionButton: FloatingActionButton.extended(onPressed: () => unawaited(_form()), icon: const Icon(Icons.add), label: Text(t('jobs.new'))),
      body: RefreshIndicator(
        onRefresh: _load,
        child: ListView(
          padding: const EdgeInsets.only(bottom: 96),
          children: [
            Padding(padding: const EdgeInsets.all(16), child: Text(t('jobs.lead'))),
            if (_schedules.isNotEmpty) heading(t('schedule.list')),
            for (final s in _schedules)
              ListTile(
                title: Text(s.goal, maxLines: 3, overflow: TextOverflow.ellipsis),
                subtitle: Text([_when(s), if (s.note.isNotEmpty) s.note == 'busy' ? t('schedule.busy') : errorText(s.note)].join('\n')),
                onTap: s.lastChatId == null ? null : () => showChat(context, ref, s.lastChatId!),
                trailing: Row(
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    if (s.enabled || s.kind != 'once')
                      Semantics(
                        label: t('schedule.enabled'),
                        child: Switch(value: s.enabled, onChanged: (on) => unawaited(_change('PATCH', s, {'enabled': on}))),
                      ),
                    if (s.kind != 'folder') IconButton(tooltip: t('form.edit'), icon: const Icon(Icons.edit_outlined), onPressed: () => unawaited(_form(s))),
                    IconButton(
                      tooltip: t('schedule.delete'),
                      icon: const Icon(Icons.delete_outline),
                      onPressed: () async {
                        if (await confirm(context, s.goal, t('schedule.delete'))) await _change('DELETE', s, const {});
                      },
                    ),
                  ],
                ),
              ),
            heading(t('jobs.list')),
            if (jobs != null && jobs.isEmpty) Padding(padding: const EdgeInsets.symmetric(horizontal: 16), child: Text(t('jobs.empty'))),
            for (final j in jobs ?? const <Job>[])
              ListTile(
                title: Text(j.goal, maxLines: 3, overflow: TextOverflow.ellipsis),
                subtitle: Text(
                  [
                    t('job.${j.status}'),
                    if (j.steps.isNotEmpty) t('job.progress', {'done': '${j.steps.where((s) => s.status == 'done').length}', 'total': '${j.steps.length}'}),
                    moment(j.createdAt),
                  ].join(' '),
                ),
                onTap: () => showChat(context, ref, j.chatId),
              ),
          ],
        ),
      ),
    );
  }
}

/// Görevi hemen başlatır, zamanlar ya da kurulu olanı değiştirir. Kurulan görev için true döner.
class JobForm extends ConsumerStatefulWidget {
  const JobForm({super.key, this.schedule});
  final Schedule? schedule;
  @override
  ConsumerState<JobForm> createState() => _JobFormState();
}

class _JobFormState extends ConsumerState<JobForm> {
  late final _old = widget.schedule;
  late final _at = (_old?.nextAt ?? 0) > 0 ? DateTime.fromMillisecondsSinceEpoch(_old!.nextAt) : null;
  late final _goal = TextEditingController(text: _old?.goal);
  late final _time = TextEditingController(text: _old == null || _old.kind == 'once' && _at == null ? '08:00' : clock(_at == null ? _old.minute : _at.hour * 60 + _at.minute));
  late final _minutes = TextEditingController(text: '${_old?.minutes ?? 30}'), _calls = TextEditingController(text: '${_old?.calls ?? 30}');
  bool _research = false, _askPlan = true, _busy = false;
  late bool _allowWeb = _old?.allowWeb ?? false;
  late String _when = _old?.kind ?? 'now';
  late String _model = _old?.model ?? ''; // yalnızca düzenlerken
  late int _days = _old?.kind == 'weekly' ? _old!.weekdays : 127;
  late int _day = _old?.kind == 'once' && _at != null ? max(0, _daysUntil(_at)) : 0;

  static int _daysUntil(DateTime d) {
    final now = DateTime.now();
    return DateTime.utc(d.year, d.month, d.day).difference(DateTime.utc(now.year, now.month, now.day)).inDays;
  }

  @override
  void dispose() {
    for (final c in [_goal, _time, _minutes, _calls]) {
      c.dispose();
    }
    super.dispose();
  }

  DateTime _date(int ahead) {
    final now = DateTime.now();
    return DateTime(now.year, now.month, now.day + ahead);
  }

  Future<void> _save(String model) async {
    setState(() => _busy = true);
    final api = ref.read(apiProvider), when = _research ? 'now' : _when, minute = minuteOf(_time.text);
    final common = {'goal': _goal.text.trim(), 'model': model, 'minutes': int.tryParse(_minutes.text) ?? 0, 'calls': int.tryParse(_calls.text) ?? 0, 'allowWeb': _allowWeb && !_research};
    await attempt(context, () async {
      if (when == 'now') {
        final reply = await api.post('/jobs', {...common, 'kind': _research ? 'research' : 'task', 'askPlan': _askPlan || _research});
        unawaited(ref.read(libraryProvider.notifier).refresh().catchError((_) {}));
        if (mounted) showChat(context, ref, (reply['job'] as Map)['chatId'] as String);
        return;
      }
      final day = _date(_day);
      await api.call(_old == null ? 'POST' : 'PUT', _old == null ? '/schedules' : '/schedules/${_old.id}', {
        ...common,
        'kind': when,
        if (when == 'weekly') ...{'minute': minute, 'weekdays': _days},
        if (when == 'once') 'nextAt': DateTime(day.year, day.month, day.day, minute! ~/ 60, minute % 60).millisecondsSinceEpoch,
      });
      if (mounted) Navigator.pop(context, true);
    });
    if (mounted) setState(() => _busy = false);
  }

  @override
  Widget build(BuildContext context) {
    final library = ref.watch(libraryProvider), model = _old == null ? ref.read(choicesProvider.notifier).modelFor(library) : _model;
    ref.watch(choicesProvider);
    final when = _research ? 'now' : _when, quiet = Theme.of(context).textTheme.bodySmall;
    final ready = _goal.text.trim().isNotEmpty && model.isNotEmpty && (when == 'now' || minuteOf(_time.text) != null && (when != 'weekly' || _days != 0));
    return FormPage(
      title: t(_old == null ? 'jobs.new' : 'schedule.editing'),
      children: [
        if (_old == null) Pick(label: t('job.kind'), value: _research, options: [(t('job.kind.task'), false), (t('job.kind.research'), true)], onChanged: (v) => setState(() => _research = v)),
        if (_research) Text(t('research.help'), style: quiet),
        TextField(
          controller: _goal,
          minLines: 3,
          maxLines: 8,
          maxLength: 4000,
          textCapitalization: TextCapitalization.sentences,
          decoration: InputDecoration(labelText: t(_research ? 'research.question' : 'job.goal'), alignLabelWithHint: true),
          onChanged: (_) => setState(() {}),
        ),
        if (!_research)
          Pick(
            label: t('schedule.when'),
            value: _when,
            options: [
              for (final w in [if (_old == null) 'now', 'once', 'weekly']) (t('schedule.kind.$w'), w),
            ],
            onChanged: (v) => setState(() => _when = v),
          ),
        if (when == 'once') Pick(label: t('schedule.day'), value: _day, options: [for (var i = 0; i <= max(90, _day); i++) (shortDate(_date(i)), i)], onChanged: (v) => setState(() => _day = v)),
        if (when != 'now')
          TextField(
            controller: _time,
            keyboardType: TextInputType.datetime,
            decoration: InputDecoration(labelText: t('schedule.time'), hintText: '08:00', errorText: minuteOf(_time.text) == null ? t('schedule.badTime') : null),
            onChanged: (_) => setState(() {}),
          ),
        if (when == 'weekly')
          Wrap(
            spacing: 6,
            children: [
              for (final d in const [1, 2, 3, 4, 5, 6, 0]) FilterChip(label: Text(weekdayNames[d]), selected: _days >> d & 1 == 1, onSelected: (_) => setState(() => _days ^= 1 << d)),
            ],
          ),
        if (when != 'now') Text(t('schedule.help'), style: quiet),
        if (_old == null)
          const ModelPick()
        else
          Pick(
            label: t('composer.model'),
            value: _model,
            options: [
              for (final m in {_old.model, ...library.models}) (m, m),
            ],
            onChanged: (v) => setState(() => _model = v),
          ),
        if (!_research && model.isNotEmpty && !library.toolModels.contains(model)) Text(t('job.noTools'), style: quiet),
        NumberField(label: t('job.minutes'), controller: _minutes),
        if (!_research) NumberField(label: t('job.calls'), controller: _calls),
        if (when == 'now' && !_research) CheckboxListTile(contentPadding: EdgeInsets.zero, title: Text(t('job.askPlan')), value: _askPlan, onChanged: (v) => setState(() => _askPlan = v!)),
        if (!_research) CheckboxListTile(contentPadding: EdgeInsets.zero, title: Text(t('job.allowWeb')), value: _allowWeb, onChanged: (v) => setState(() => _allowWeb = v!)),
        FilledButton(
          onPressed: _busy || !ready ? null : () => unawaited(_save(model)),
          child: Text(
            t(
              _old != null
                  ? 'form.save'
                  : _research
                  ? 'research.start'
                  : when == 'now'
                  ? 'job.start'
                  : 'schedule.save',
            ),
          ),
        ),
      ],
    );
  }
}

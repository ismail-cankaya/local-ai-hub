import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../models.dart';
import '../state.dart';
import '../strings.dart';
import 'forms.dart';
import 'home.dart';

const _day = Duration.millisecondsPerDay;

/// Kişiler; yalnızca sahibin telefonunda. Kalıcı silme ve cihaz eşleme bilgisayardadır (ADR-0035).
class UsersScreen extends ConsumerStatefulWidget {
  const UsersScreen({super.key});
  @override
  ConsumerState<UsersScreen> createState() => _UsersScreenState();
}

class _UsersScreenState extends ConsumerState<UsersScreen> {
  List<Person>? _people;

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addPostFrameCallback((_) => unawaited(_show(ref.read(apiProvider).get('/users'))));
  }

  Future<bool> _show(Future<Json> reply) => attempt(context, () async {
    final people = peopleOf(await reply);
    if (mounted) setState(() => _people = people);
  });

  Future<void> _edit(Person? p) async {
    final changed = await openPage<Json>(context, PersonForm(p));
    if (changed != null && mounted) setState(() => _people = peopleOf(changed));
  }

  String _about(Person p) => [
    t('users.${p.role}'),
    p.closed
        ? t('users.closed')
        : p.expiresAt > 0
        ? t('users.until', {'date': shortDate(DateTime.fromMillisecondsSinceEpoch(p.expiresAt))})
        : '',
    p.dailyLimit > 0 ? t('users.usedOf', {'used': '${p.usedToday}', 'limit': '${p.dailyLimit}'}) : t('users.used', {'used': '${p.usedToday}'}),
    if (p.models.isNotEmpty) t('users.only', {'models': p.models.join(', ')}),
  ].where((s) => s.isNotEmpty).join(' · ');

  @override
  Widget build(BuildContext context) {
    final others = _people?.where((p) => p.role != 'owner').toList();
    return FormPage(
      title: t('users.title'),
      children: [
        Text(t('users.lead')),
        if (others != null && others.isEmpty) Text(t('users.none')),
        for (final p in others ?? const <Person>[])
          Card(
            margin: EdgeInsets.zero,
            child: Padding(
              padding: const EdgeInsets.fromLTRB(16, 12, 8, 4),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(p.name, style: Theme.of(context).textTheme.titleMedium),
                  Text(_about(p)),
                  Row(
                    children: [
                      TextButton(onPressed: () => unawaited(_edit(p)), child: Text(t('users.edit'))),
                      if (!p.closed) TextButton(onPressed: () => unawaited(_show(ref.read(apiProvider).post('/users/${p.id}/close'))), child: Text(t('users.close'))),
                    ],
                  ),
                ],
              ),
            ),
          ),
        FilledButton(onPressed: () => unawaited(_edit(null)), child: Text(t('users.add'))),
        Text(t('users.phoneHelp'), style: Theme.of(context).textTheme.bodySmall),
      ],
    );
  }
}

/// Kişi ekler ya da değiştirir; kaydedilince servisin yeni listesini döner.
class PersonForm extends ConsumerStatefulWidget {
  const PersonForm(this.person, {super.key});
  final Person? person;
  @override
  ConsumerState<PersonForm> createState() => _PersonFormState();
}

class _PersonFormState extends ConsumerState<PersonForm> {
  late final _left = (widget.person?.expiresAt ?? 0) == 0 ? 0 : ((widget.person!.expiresAt - DateTime.now().millisecondsSinceEpoch) / _day).ceil().clamp(1, 365);
  late final _name = TextEditingController(text: widget.person?.name ?? '');
  late final _limit = TextEditingController(text: '${widget.person?.dailyLimit ?? 0}');
  late final _days = TextEditingController(text: '$_left');
  late String _role = widget.person?.role == 'guest' ? 'guest' : 'member';
  late final _only = {...?widget.person?.models};
  bool _busy = false;

  @override
  void dispose() {
    for (final c in [_name, _limit, _days]) {
      c.dispose();
    }
    super.dispose();
  }

  Future<void> _save() async {
    setState(() => _busy = true);
    final p = widget.person, days = int.tryParse(_days.text) ?? 0;
    await attempt(context, () async {
      final reply = await ref.read(apiProvider).post('/users', {
        'id': ?p?.id,
        'name': _name.text.trim(),
        'role': _role,
        'dailyLimit': int.tryParse(_limit.text) ?? 0,
        'models': [..._only],
        // Süre yalnızca değiştirildiyse gönderilir; yoksa her kaydetme onu uzatırdı.
        if (p == null || days != _left) 'days': days,
      });
      if (mounted) Navigator.pop(context, reply);
    });
    if (mounted) setState(() => _busy = false);
  }

  @override
  Widget build(BuildContext context) {
    final guest = _role == 'guest', models = ref.watch(libraryProvider).models;
    return FormPage(
      title: widget.person?.name ?? t('users.add'),
      children: [
        TextField(
          controller: _name,
          maxLength: 60,
          decoration: InputDecoration(labelText: t('users.name')),
          onChanged: (_) => setState(() {}),
        ),
        Pick(
          label: t('users.role'),
          value: _role,
          options: [(t('users.member'), 'member'), (t('users.guest'), 'guest')],
          onChanged: (v) => setState(() {
            _role = v;
            if (v == 'guest' && (int.tryParse(_days.text) ?? 0) == 0) _days.text = '1';
          }),
        ),
        Text(t(guest ? 'users.guestHelp' : 'users.memberHelp'), style: Theme.of(context).textTheme.bodySmall),
        NumberField(label: t(guest ? 'users.days' : 'users.daysOptional'), controller: _days),
        NumberField(label: t('users.limit'), controller: _limit),
        if (models.isNotEmpty) Text(t('users.models')),
        Wrap(
          spacing: 8,
          children: [
            for (final m in {...models, ..._only}) FilterChip(label: Text(m), selected: _only.contains(m), onSelected: (on) => setState(() => on ? _only.add(m) : _only.remove(m))),
          ],
        ),
        FilledButton(onPressed: _busy || _name.text.trim().isEmpty ? null : () => unawaited(_save()), child: Text(t('form.save'))),
      ],
    );
  }
}

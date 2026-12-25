import 'dart:async';

import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../api.dart';
import '../models.dart';
import '../state.dart';
import '../strings.dart';

/// Bilgisayardaki servisin ve bu uygulamanın sürümü (ADR-0039).
class Updates extends ConsumerStatefulWidget {
  const Updates({super.key});
  @override
  ConsumerState<Updates> createState() => _UpdatesState();
}

class _UpdatesState extends ConsumerState<Updates> {
  Json? _pc; // null: sahibi değil ya da henüz okunmadı
  String _phone = '';
  String? _offered; // null: bilgisayara sorulamadı; boş: bilgisayarda uygulama yok
  String? _pcNote, _phoneNote;
  bool _busy = false;
  Timer? _watch;

  @override
  void initState() {
    super.initState();
    unawaited(_load());
  }

  @override
  void dispose() {
    _watch?.cancel();
    super.dispose();
  }

  Future<void> _load() async {
    final phone = await ref.read(deviceProvider).version();
    if (mounted) setState(() => _phone = phone);
    try {
      final app = await ref.read(apiProvider).get('/app');
      if (mounted) setState(() => _offered = app['version'] as String);
      _show(await ref.read(apiProvider).get('/update'));
    } on ApiException {
      // Üye ve misafir bilgisayarı güncelleyemez; bağlantı yoksa bu bölüm boş kalır.
    }
  }

  void _show(Json pc) {
    if (!mounted) return;
    setState(() => _pc = pc);
    _watch?.cancel();
    // Sürüm değişirken bilgisayar kısa süre cevap vermez; sormaya devam edilir.
    if (pc['phase'] != '') _watch = Timer(const Duration(seconds: 2), () => unawaited(_poll(pc)));
  }

  Future<void> _poll(Json before) async {
    try {
      final now = await ref.read(apiProvider).get('/update');
      if (now['version'] != before['version']) {
        _pcNote = t('settings.pcDone');
        unawaited(_load());
      }
      _show(now);
    } on ApiException {
      _show(before);
    }
  }

  Future<void> _ask(String path) async {
    setState(() {
      _busy = true;
      _pcNote = null;
    });
    try {
      _show(await ref.read(apiProvider).post(path));
    } on ApiException catch (e) {
      _pcNote = errorText(e.code);
    }
    if (mounted) setState(() => _busy = false);
  }

  Future<void> _install() async {
    setState(() {
      _busy = true;
      _phoneNote = t('settings.phoneDownloading');
    });
    try {
      await ref.read(deviceProvider).installApp();
      _phoneNote = null;
    } on PlatformException {
      _phoneNote = t('settings.phoneFailed');
    }
    if (mounted) setState(() => _busy = false);
  }

  String _state(Json pc) {
    final failed = pc['failed'] as Map?, error = pc['errorCode'] as String?;
    if (_pcNote != null) return _pcNote!;
    if (pc['phase'] == 'downloading') {
      return t('update.downloading', {
        for (final key in ['done', 'total']) key: '${(pc[key] as int) ~/ (1 << 20)} MB',
      });
    }
    if (pc['phase'] != '') return t('update.${pc['phase']}');
    if (error != null) return errorText(error);
    if (pc['enabled'] != true) return t('update.off');
    if (pc['latest'] != null) return t('update.found', {'version': pc['latest'] as String});
    if (failed != null) {
      final at = DateTime.fromMillisecondsSinceEpoch(failed['at'] as int);
      return t('update.failed', {'version': failed['version'] as String, 'at': MaterialLocalizations.of(context).formatShortDate(at)});
    }
    return pc['checked'] == true ? t('update.latest') : '';
  }

  @override
  Widget build(BuildContext context) {
    final pc = _pc;
    final offered = _offered, newer = offered != null && offered.isNotEmpty && offered != _phone;
    final about = _phoneNote ?? (offered == null ? null : t(newer ? 'settings.phoneNew' : 'settings.phoneSame', {'version': offered}));
    final note = pc == null ? '' : _state(pc);
    return Column(
      children: [
        if (pc != null)
          ListTile(
            contentPadding: EdgeInsets.zero,
            title: Text(t('settings.pc', {'version': pc['version'] as String})),
            subtitle: note.isEmpty ? null : Semantics(liveRegion: true, child: Text(note)),
            trailing: pc['enabled'] != true || pc['phase'] != ''
                ? null
                : TextButton(
                    onPressed: _busy ? null : () => unawaited(_ask(pc['latest'] == null ? '/update/check' : '/update/install')),
                    child: Text(t(pc['latest'] == null ? 'settings.pcCheck' : 'settings.pcInstall')),
                  ),
          ),
        ListTile(
          contentPadding: EdgeInsets.zero,
          title: Text(t('settings.phone', {'version': _phone})),
          subtitle: about == null ? null : Text(about),
          trailing: !newer ? null : TextButton(onPressed: _busy ? null : () => unawaited(_install()), child: Text(t('settings.phoneInstall'))),
        ),
      ],
    );
  }
}

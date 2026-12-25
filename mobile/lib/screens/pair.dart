import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../api.dart';
import '../state.dart';
import '../strings.dart';

class PairScreen extends ConsumerStatefulWidget {
  const PairScreen({super.key});
  @override
  ConsumerState<PairScreen> createState() => _PairScreenState();
}

class _PairScreenState extends ConsumerState<PairScreen> {
  final _address = TextEditingController(), _code = TextEditingController();
  String? _error;
  bool _busy = false;

  @override
  void dispose() {
    _address.dispose();
    _code.dispose();
    super.dispose();
  }

  Future<void> _pair() async {
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      await ref.read(connectionProvider.notifier).pair(_address.text, _code.text);
    } on ApiException catch (e) {
      if (mounted) setState(() => _error = e.code);
    }
    if (mounted) setState(() => _busy = false);
  }

  /// Bilgisayardaki bağlantı yapıştırılınca kod kendi kutusuna geçer.
  void _split(String text) {
    try {
      final parsed = parseAddress(text);
      if (parsed.code != null) {
        _address.text = parsed.base.host;
        _code.text = parsed.code!;
      }
    } on ApiException {
      // Yazılmakta olan adres.
    }
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    return Scaffold(
      body: SafeArea(
        child: ListView(
          padding: const EdgeInsets.fromLTRB(24, 64, 24, 24),
          children: [
            Text(
              t('app.name'),
              style: theme.textTheme.headlineMedium?.copyWith(color: theme.colorScheme.primary, fontWeight: FontWeight.w700),
            ),
            const SizedBox(height: 12),
            Text(t('pair.help')),
            const SizedBox(height: 28),
            TextField(
              controller: _address,
              onChanged: _split,
              keyboardType: TextInputType.url,
              autocorrect: false,
              decoration: InputDecoration(labelText: t('pair.address'), hintText: t('pair.addressHint')),
            ),
            const SizedBox(height: 16),
            TextField(
              controller: _code,
              keyboardType: TextInputType.number,
              maxLength: 6,
              decoration: InputDecoration(labelText: t('pair.code6'), counterText: ''),
            ),
            if (_error != null)
              Padding(
                padding: const EdgeInsets.only(top: 16),
                child: Text(errorText(_error!), style: TextStyle(color: theme.colorScheme.error)),
              ),
            const SizedBox(height: 24),
            FilledButton(onPressed: _busy ? null : _pair, child: Text(t('pair.submit'))),
          ],
        ),
      ),
    );
  }
}

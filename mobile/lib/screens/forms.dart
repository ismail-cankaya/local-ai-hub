import 'dart:async';

import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../api.dart';
import '../state.dart';
import '../strings.dart';
import 'home.dart';

/// Gün adları pazardan başlar; servis de günleri böyle numaralar.
List<String> get weekdayNames => t('week.short').split(',');

/// Telefonun dilinden bağımsız, kısa gün ve saat.
String shortDate(DateTime d) => '${two(d.day)}.${two(d.month)}.${d.year} ${weekdayNames[d.weekday % 7]}';
String clock(int minute) => '${two(minute ~/ 60)}:${two(minute % 60)}';
String two(int n) => '$n'.padLeft(2, '0');
String moment(int ms) {
  final d = DateTime.fromMillisecondsSinceEpoch(ms);
  return '${two(d.day)}.${two(d.month)}.${d.year} ${two(d.hour)}:${two(d.minute)}';
}

/// "8:05" ya da "0805" yazımını günün dakikasına çevirir.
int? minuteOf(String text) {
  final m = RegExp(r'^(\d{1,2})[:. ]?(\d{2})$').firstMatch(text.trim());
  if (m == null) return null;
  final hour = int.parse(m[1]!), minute = int.parse(m[2]!);
  return hour < 24 && minute < 60 ? hour * 60 + minute : null;
}

/// Listeden seçilen alan.
class Pick<T> extends StatelessWidget {
  const Pick({super.key, required this.label, required this.value, required this.options, required this.onChanged});
  final String label;
  final T value;
  final List<(String, T)> options;
  final ValueChanged<T> onChanged;
  @override
  Widget build(BuildContext context) => DropdownButtonFormField<T>(
    initialValue: value,
    isExpanded: true,
    decoration: InputDecoration(labelText: label),
    items: [
      for (final (name, v) in options)
        DropdownMenuItem(
          value: v,
          child: Text(name, overflow: TextOverflow.ellipsis),
        ),
    ],
    onChanged: (v) => onChanged(v as T),
  );
}

/// Kurulu modellerden birini seçtirir; seçim sohbetlerle ortaktır.
class ModelPick extends ConsumerWidget {
  const ModelPick({super.key});
  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final library = ref.watch(libraryProvider), choices = ref.watch(choicesProvider), notifier = ref.read(choicesProvider.notifier);
    final model = notifier.modelFor(library);
    if (model.isEmpty) return Text(t('composer.noModel'));
    return Pick(
      key: ValueKey(model),
      label: t('composer.model'),
      value: model,
      options: [for (final m in library.models) (m, m)],
      onChanged: (v) => notifier.set(choices.copyWith(model: v)),
    );
  }
}

class NumberField extends StatelessWidget {
  const NumberField({super.key, required this.label, required this.controller});
  final String label;
  final TextEditingController controller;
  @override
  Widget build(BuildContext context) => TextField(
    controller: controller,
    keyboardType: TextInputType.number,
    inputFormatters: [FilteringTextInputFormatter.digitsOnly],
    decoration: InputDecoration(labelText: label),
  );
}

/// Alanları aralıklı dizen, klavye açılınca kayan sayfa.
class FormPage extends StatelessWidget {
  const FormPage({super.key, required this.title, required this.children});
  final String title;
  final List<Widget> children;
  @override
  Widget build(BuildContext context) => Scaffold(
    appBar: AppBar(title: Text(title)),
    body: SafeArea(
      child: SingleChildScrollView(
        padding: const EdgeInsets.all(16),
        child: Column(crossAxisAlignment: CrossAxisAlignment.stretch, spacing: 14, children: children),
      ),
    ),
  );
}

Future<T?> openPage<T>(BuildContext context, Widget page) => Navigator.of(context).push(MaterialPageRoute<T>(builder: (_) => page));

/// Bütün ekranları kapatıp sohbeti gösterir.
void showChat(BuildContext context, WidgetRef ref, String chatId) {
  ref.read(openChatProvider.notifier).open(chatId);
  Navigator.of(context).popUntil((route) => route.isFirst);
}

Future<bool> confirm(BuildContext context, String question, String yes) async =>
    await showDialog<bool>(
      context: context,
      builder: (context) => AlertDialog(
        content: Text(question),
        actions: [
          TextButton(onPressed: () => Navigator.pop(context, false), child: Text(t('common.cancel'))),
          FilledButton(onPressed: () => Navigator.pop(context, true), child: Text(yes)),
        ],
      ),
    ) ??
    false;

/// Biçimi sorar, belgeyi bilgisayarda hazırlatır ve telefonda seçilen yere kaydeder.
Future<void> saveDocument(BuildContext context, WidgetRef ref, String path, {bool slides = true}) async {
  final api = ref.read(apiProvider), device = ref.read(deviceProvider), messenger = ScaffoldMessenger.of(context);
  final format = await showModalBottomSheet<String>(
    context: context,
    showDragHandle: true,
    builder: (context) => SafeArea(
      child: Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          for (final f in ['docx', 'pdf', if (slides) 'pptx']) ListTile(leading: const Icon(Icons.description_outlined), title: Text(t('export.$f')), onTap: () => Navigator.pop(context, f)),
        ],
      ),
    ),
  );
  if (format == null || !context.mounted) return;
  messenger
    ..clearSnackBars()
    ..showSnackBar(SnackBar(content: Text(t('export.busy')), duration: const Duration(minutes: 5)));
  await attempt(context, () async {
    final ({String name, String type, Uint8List bytes}) file;
    final bool saved;
    try {
      file = await api.download('$path${path.contains('?') ? '&' : '?'}format=$format');
      saved = await device.save(file.name, file.type, file.bytes);
    } on PlatformException {
      throw ApiException('save_failed');
    } finally {
      messenger.clearSnackBars();
    }
    if (saved) messenger.showSnackBar(SnackBar(content: Text(t('export.saved', {'name': file.name}))));
  });
}

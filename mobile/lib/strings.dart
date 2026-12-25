import 'dart:convert';

import 'package:flutter/services.dart';
import 'package:flutter/widgets.dart';

Map<String, String> _texts = const {};

/// Web'in dil dosyasını ve uygulamaya özel metinleri yükler. Dil telefonunkidir; İngilizce değilse Türkçe.
Future<void> loadStrings({AssetBundle? from, String? language}) async {
  final bundle = from ?? rootBundle;
  final name = (language ?? WidgetsBinding.instance.platformDispatcher.locale.languageCode) == 'en' ? 'en' : 'tr';
  _texts = {
    for (final file in ['assets/$name.json', 'assets/${name}_mobile.json']) ...(jsonDecode(await bundle.loadString(file)) as Map<String, dynamic>).cast<String, String>(),
  };
}

String t(String key, [Map<String, String> values = const {}]) {
  var text = _texts[key] ?? key;
  values.forEach((name, value) => text = text.replaceAll('{$name}', value));
  return text;
}

/// Dil dosyasında olmayabilecek anahtar için.
String textOr(String key, String fallback) => _texts[key] ?? fallback;

String errorText(String code) => _texts['error.$code'] ?? t('error.unknown');

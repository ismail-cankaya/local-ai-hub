import 'dart:convert';

import 'package:flutter/services.dart';

Map<String, String> _texts = const {};

/// Web'in dil dosyasını ve uygulamaya özel metinleri yükler.
Future<void> loadStrings([AssetBundle? from]) async {
  final bundle = from ?? rootBundle;
  _texts = {
    for (final name in ['assets/tr.json', 'assets/tr_mobile.json']) ...(jsonDecode(await bundle.loadString(name)) as Map<String, dynamic>).cast<String, String>(),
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

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import 'screens/home.dart';
import 'screens/pair.dart';
import 'state.dart';
import 'strings.dart';

/// Renkler web arayüzünün renkleridir: kobalt, turkuaz, sır beyazı.
ThemeData hubTheme(Brightness brightness) {
  final dark = brightness == Brightness.dark;
  final scheme = ColorScheme.fromSeed(
    seedColor: const Color(0xFF1B2F7D),
    brightness: brightness,
    primary: dark ? const Color(0xFFA9BCFF) : const Color(0xFF1B2F7D),
    secondary: dark ? const Color(0xFF4FD0C7) : const Color(0xFF0B7F7A),
    error: dark ? const Color(0xFFFF9C8C) : const Color(0xFFB93A2B),
    surface: dark ? const Color(0xFF101A3A) : const Color(0xFFF4F8FC),
    onSurface: dark ? const Color(0xFFE3E9F6) : const Color(0xFF1D2540),
  );
  const side = Color(0xFF1B2F7D);
  return ThemeData(
    colorScheme: scheme,
    scaffoldBackgroundColor: scheme.surface,
    appBarTheme: AppBarTheme(
      backgroundColor: dark ? const Color(0xFF0B1330) : side,
      foregroundColor: Colors.white,
      titleTextStyle: const TextStyle(fontSize: 17, fontWeight: FontWeight.w600, color: Colors.white),
    ),
    drawerTheme: DrawerThemeData(backgroundColor: scheme.surface),
    inputDecorationTheme: InputDecorationTheme(border: OutlineInputBorder(borderRadius: BorderRadius.circular(10))),
    filledButtonTheme: FilledButtonThemeData(
      style: FilledButton.styleFrom(shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(8))),
    ),
  );
}

class HubApp extends ConsumerWidget {
  const HubApp({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final connection = ref.watch(connectionProvider);
    return MaterialApp(
      title: t('app.name'),
      debugShowCheckedModeBanner: false,
      theme: hubTheme(Brightness.light),
      darkTheme: hubTheme(Brightness.dark),
      home: switch (connection) {
        AsyncData(value: null) => const PairScreen(),
        AsyncData() => const HomeScreen(),
        AsyncError() => const PairScreen(), // kasa okunamıyorsa yeniden eşlenir
        _ => const Scaffold(),
      },
    );
  }
}

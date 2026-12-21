import 'dart:async';
import 'dart:io';

import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';

/// Loads the real brand fonts and the Material icon font so golden images show
/// text and icons instead of placeholder boxes. Fonts come from
/// `tool/fetch_fonts.sh`; without them golden tests are skipped.
Future<void> testExecutable(FutureOr<void> Function() testMain) async {
  TestWidgetsFlutterBinding.ensureInitialized();
  await loadTestFonts();
  return testMain();
}

bool fontsAvailable = false;

Future<void> loadTestFonts() async {
  Future<void> load(String family, List<String> files) async {
    final existing = files.where((f) => File(f).existsSync()).toList();
    if (existing.isEmpty) return;
    final loader = FontLoader(family);
    for (final f in existing) {
      loader.addFont(Future.value(ByteData.sublistView(File(f).readAsBytesSync())));
    }
    await loader.load();
  }

  final sans = Directory('assets/fonts').existsSync()
      ? Directory('assets/fonts').listSync().map((e) => e.path).where((p) => p.contains('PlusJakartaSans')).toList()
      : <String>[];
  final mono = Directory('assets/fonts').existsSync()
      ? Directory('assets/fonts').listSync().map((e) => e.path).where((p) => p.contains('JetBrainsMono')).toList()
      : <String>[];
  fontsAvailable = sans.isNotEmpty && mono.isNotEmpty;
  await load('Plus Jakarta Sans', sans);
  await load('JetBrains Mono', mono);
  final root = Platform.environment['FLUTTER_ROOT'] ?? _flutterRootFromExecutable();
  if (root != null) {
    await load('MaterialIcons', ['$root/bin/cache/artifacts/material_fonts/MaterialIcons-Regular.otf']);
  }
}

String? _flutterRootFromExecutable() {
  // flutter_tester lives in <root>/bin/cache/artifacts/engine/<platform>/.
  final exe = Platform.resolvedExecutable;
  final i = exe.indexOf('/bin/cache/');
  return i > 0 ? exe.substring(0, i) : null;
}

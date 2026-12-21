@Tags(['golden'])
library;

import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';

import '../flutter_test_config.dart';
import '../support/app_harness.dart';

/// Visual regression for the adaptive shell. Rendered at 1x to keep the PNGs
/// small; regenerate with `flutter test --update-goldens --tags golden` after
/// intended UI changes (Linux, fonts from tool/fetch_fonts.sh).
void main() {
  final cases = <(String, Size, TargetPlatform, ThemeMode, String?)>[
    ('phone_android_dark', phone, TargetPlatform.android, ThemeMode.dark, null),
    ('phone_android_light', phone, TargetPlatform.android, ThemeMode.light, null),
    ('phone_ios_dark', phone, TargetPlatform.iOS, ThemeMode.dark, null),
    ('tablet_android_dark', tablet, TargetPlatform.android, ThemeMode.dark, null),
    ('tablet_ios_light', tablet, TargetPlatform.iOS, ThemeMode.light, null),
    ('phone_transactions_dark', phone, TargetPlatform.android, ThemeMode.dark, 'Umsätze'),
    ('tablet_transactions_light', tablet, TargetPlatform.android, ThemeMode.light, 'Umsätze'),
    ('phone_contracts_light', phone, TargetPlatform.iOS, ThemeMode.light, 'Verträge'),
    ('tablet_analytics_dark', tablet, TargetPlatform.android, ThemeMode.dark, 'Analyse'),
  ];

  for (final (name, size, platform, theme, tab) in cases) {
    testWidgets(name, skip: !fontsAvailable, (tester) async {
      await pumpOmerta(tester, size: size, platform: platform, theme: theme, pixelRatio: 1);
      if (tab != null) {
        await tester.tap(find.text(tab).last);
        await settle(tester);
      }
      await expectLater(find.byType(MaterialApp), matchesGoldenFile('goldens/$name.png'));
    });
  }
}

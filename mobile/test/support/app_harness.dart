import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:intl/date_symbol_data_local.dart';
import 'package:material_ui/material_ui.dart' hide LockState;
import 'package:omerta/app/app.dart';
import 'package:omerta/core/api.dart';
import 'package:omerta/core/app_lock.dart';
import 'package:omerta/core/clock.dart';
import 'package:omerta/core/preferences.dart';
import 'package:omerta/core/session.dart';
import 'package:omerta/core/storage.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'fake_transport.dart';

/// The day the demo fixtures were captured; relative dates in them line up with it.
/// A UTC instant (10:30 in Europe/Berlin, where the goldens were rendered), so
/// "last sync N hours ago" does not depend on the machine's time zone.
final fixtureNow = DateTime.utc(2026, 12, 18, 9, 30);

const phone = Size(393, 852);
const tablet = Size(1194, 834);

/// Pumps the full app, paired (demo session) and unlocked, against [FakeTransport].
Future<FakeTransport> pumpOmerta(
  WidgetTester tester, {
  Size size = phone,
  ThemeMode theme = ThemeMode.dark,
  String locale = 'de',
  TargetPlatform platform = TargetPlatform.android,
  FakeTransport? transport,
  double pixelRatio = 3,
}) async {
  AppClock.freeze(fixtureNow);
  addTearDown(AppClock.reset);
  await initializeDateFormatting(locale);
  debugDefaultTargetPlatformOverride = platform;
  addTearDown(() => debugDefaultTargetPlatformOverride = null);
  tester.view.physicalSize = size * pixelRatio;
  tester.view.devicePixelRatio = pixelRatio;
  addTearDown(tester.view.reset);

  SharedPreferences.setMockInitialValues({'theme_mode': theme.name, 'locale': locale, 'haptics': false});
  final prefs = await SharedPreferences.getInstance();
  final fake = transport ?? FakeTransport();
  await tester.pumpWidget(
    ProviderScope(
      retry: (count, error) => null,
      overrides: [
        secureStoreProvider.overrideWithValue(MemorySecureStore()),
        sharedPreferencesProvider.overrideWithValue(prefs),
        initialSessionProvider.overrideWithValue(
          ServerSession(
            serverId: 'demo',
            baseUrl: Uri.parse('https://demo.omerta.example'),
            token: 'omrd_fixture',
            deviceId: 'device-fixture',
            deviceName: 'Pixel',
            demo: true,
          ),
        ),
        initialLockProvider.overrideWithValue(const LockState(locked: false, hasPin: false)),
        transportFactoryProvider.overrideWithValue((_, _) => fake),
      ],
      child: const OmertaApp(),
    ),
  );
  await settle(tester);
  return fake;
}

/// pumpAndSettle with a bound: progress indicators would otherwise never settle.
Future<void> settle(WidgetTester tester) async {
  for (var i = 0; i < 30; i++) {
    await tester.pump(const Duration(milliseconds: 100));
  }
}

import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:intl/date_symbol_data_local.dart';
import 'package:material_ui/material_ui.dart' hide LockState;
import 'package:omerta/app/app.dart';
import 'package:omerta/core/api.dart';
import 'package:omerta/core/app_lock.dart';
import 'package:omerta/core/clock.dart';
import 'package:omerta/core/device_keys.dart';
import 'package:omerta/core/pairing.dart';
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
  bool paired = true,
  bool demo = true,
  String? workspaceId,
  bool hasPin = true,
  BiometricGate? gate,
}) async {
  AppClock.freeze(fixtureNow);
  addTearDown(AppClock.reset);
  await initializeDateFormatting(locale);
  debugDefaultTargetPlatformOverride = platform;
  addTearDown(() => debugDefaultTargetPlatformOverride = null);
  tester.view.physicalSize = size * pixelRatio;
  tester.view.devicePixelRatio = pixelRatio;
  addTearDown(tester.view.reset);

  SharedPreferences.setMockInitialValues({
    'theme_mode': theme.name,
    'locale': locale,
    'haptics': false,
    'workspace_id': ?workspaceId,
  });
  final prefs = await SharedPreferences.getInstance();
  final fake = transport ?? FakeTransport();
  await tester.pumpWidget(
    ProviderScope(
      retry: (count, error) => null,
      overrides: [
        secureStoreProvider.overrideWithValue(MemorySecureStore()),
        sharedPreferencesProvider.overrideWithValue(prefs),
        initialSessionProvider.overrideWithValue(
          !paired
              ? null
              : ServerSession(
                  serverId: demo ? 'demo' : ServerSession.serverIdFor(Uri.parse('https://demo.omerta.example')),
                  baseUrl: Uri.parse('https://demo.omerta.example'),
                  token: 'omrd_fixture',
                  deviceId: 'device-fixture',
                  deviceName: 'Pixel',
                  demo: demo,
                ),
        ),
        initialLockProvider.overrideWithValue(LockState(locked: false, hasPin: hasPin && paired && !demo)),
        if (gate != null) biometricGateProvider.overrideWithValue(gate),
        transportFactoryProvider.overrideWithValue((_, _) => fake),
        deviceKeysProvider.overrideWithValue(_NoDeviceKeys()),
      ],
      child: const OmertaApp(),
    ),
  );
  await settle(tester);
  return fake;
}

/// A device without biometrics; the plugin has no host in tests.
class _NoDeviceKeys implements DeviceKeyService {
  @override
  Future<bool> isAvailable() async => false;
  @override
  dynamic noSuchMethod(Invocation invocation) => throw StateError('no device keys in tests');
}

/// pumpAndSettle with a bound: progress indicators would otherwise never settle.
Future<void> settle(WidgetTester tester) async {
  for (var i = 0; i < 30; i++) {
    await tester.pump(const Duration(milliseconds: 100));
  }
}

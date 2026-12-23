import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:intl/date_symbol_data_local.dart';
import 'package:material_ui/material_ui.dart' hide LockState;
import 'package:shared_preferences/shared_preferences.dart';

import 'app/app.dart';
import 'core/api.dart';
import 'core/app_info.dart';
import 'core/app_lock.dart';
import 'core/clock.dart';
import 'core/demo_logos.dart';
import 'core/demo_transport.dart';
import 'core/embed_demo.dart';
import 'core/preferences.dart';
import 'core/session.dart';
import 'core/storage.dart';

/// Matches the capture timestamp of `assets/demo/demo_api.json` so relative dates
/// ("Today", "in 4 days", "last sync") align cleanly in the embedded demo.
final _demoFixtureNow = DateTime.utc(2026, 12, 18, 9, 30);

Future<void> main() async {
  WidgetsFlutterBinding.ensureInitialized();
  final embed = EmbedDemoConfig.detect();
  await AppInfo.load();

  if (embed.demo) {
    AppClock.freeze(_demoFixtureNow);
    await initializeDateFormatting(embed.localeCode ?? 'en');
    await initializeDateFormatting('de');
    await initializeDateFormatting('en');
    // Keep embedded demo preferences strictly in-memory so cross-origin/private iframes never fail.
    // ignore: invalid_use_of_visible_for_testing_member
    SharedPreferences.setMockInitialValues({
      'theme_mode': (embed.themeMode ?? ThemeMode.dark).name,
      if (embed.localeCode != null) 'locale': embed.localeCode!,
      'haptics': false,
      'user_prefs': '{"tx_seen.ws-demo":{"before":"2026-12-17T23:59:59.000Z","ids":[]}}',
    });
    final prefs = await SharedPreferences.getInstance();
    final raw = await rootBundle.loadString('assets/demo/demo_api.json');
    loadEmbeddedDemoLogos(await rootBundle.loadString('assets/demo/logos.json'));
    final transport = DemoApiTransport.fromJsonString(raw);
    runApp(
      ProviderScope(
        retry: (count, error) => null,
        overrides: [
          secureStoreProvider.overrideWithValue(MemorySecureStore()),
          sharedPreferencesProvider.overrideWithValue(prefs),
          initialSessionProvider.overrideWithValue(
            ServerSession(
              serverId: 'embedded-demo',
              baseUrl: Uri.parse('https://demo.omerta.local'),
              token: 'omrd_embedded_demo',
              deviceId: 'device-demo',
              deviceName: 'Omerta Demo',
              demo: true,
            ),
          ),
          initialLockProvider.overrideWithValue(const LockState(locked: false, hasPin: false)),
          transportFactoryProvider.overrideWithValue((_, _) => transport),
        ],
        child: const OmertaApp(),
      ),
    );
    return;
  }

  const store = PlatformSecureStore();
  final prefs = await SharedPreferences.getInstance();
  final session = await SessionController.load(store);
  final lock = await AppLockController.load(store, hasSession: session != null);
  runApp(
    ProviderScope(
      // Network errors are shown with a retry button instead of silent retries.
      retry: (count, error) => null,
      overrides: [
        secureStoreProvider.overrideWithValue(store),
        sharedPreferencesProvider.overrideWithValue(prefs),
        initialSessionProvider.overrideWithValue(session),
        initialLockProvider.overrideWithValue(lock),
      ],
      child: const OmertaApp(),
    ),
  );
}

import 'package:flutter/services.dart';
import 'package:intl/date_symbol_data_local.dart';

import 'clock.dart';
import 'demo_logos.dart';
import 'demo_transport.dart';
import 'session.dart';

/// The demo inside the app: synthetic data, no server, no network. Used on the landing page
/// and behind "Try the demo". Null while it is not running.
DemoApiTransport? bundledDemo;

final bundledDemoSession = ServerSession(
  serverId: 'embedded-demo',
  baseUrl: Uri.parse('https://demo.omerta.local'),
  token: 'omrd_embedded_demo',
  deviceId: 'device-demo',
  deviceName: 'Omerta Demo',
  demo: true,
);

/// Matches the capture timestamp of `assets/demo/demo_api.json` so relative dates
/// ("Today", "in 4 days", "last sync") align cleanly in the demo.
final _fixtureNow = DateTime.utc(2026, 12, 18, 9, 30);

Future<void> startBundledDemo() async {
  final data = await rootBundle.loadString('assets/demo/demo_api.json');
  final logos = await rootBundle.loadString('assets/demo/logos.json');
  await initializeDateFormatting('de');
  await initializeDateFormatting('en');
  AppClock.freeze(_fixtureNow);
  loadEmbeddedDemoLogos(logos);
  bundledDemo = DemoApiTransport.fromJsonString(data);
}

void endBundledDemo() {
  if (bundledDemo == null) return;
  bundledDemo = null;
  embeddedDemoLogos = null;
  AppClock.reset();
}

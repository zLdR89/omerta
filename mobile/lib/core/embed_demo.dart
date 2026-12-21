import 'package:flutter/foundation.dart';
import 'package:material_ui/material_ui.dart';

import 'embed_demo_stub.dart' if (dart.library.js_interop) 'embed_demo_web.dart' as bridge;

/// Configuration parsed from browser query parameters for the embedded landing-page demo
/// (`?demo=1&embed=1&theme=dark|light&lang=de|en`). Always inactive on native iOS/Android.
class EmbedDemoConfig {
  const EmbedDemoConfig({this.demo = false, this.embed = false, this.themeMode, this.localeCode});

  final bool demo;
  final bool embed;
  final ThemeMode? themeMode;
  final String? localeCode;

  static EmbedDemoConfig active = const EmbedDemoConfig();

  static EmbedDemoConfig detect() {
    if (!kIsWeb) return const EmbedDemoConfig();
    final qp = Uri.base.queryParameters;
    final embed = qp['embed'] == '1' || qp['embed'] == 'true';
    final demo = embed || qp['demo'] == '1' || qp['demo'] == 'true';
    final theme = switch (qp['theme']) {
      'light' => ThemeMode.light,
      'dark' => ThemeMode.dark,
      _ => null,
    };
    final lang = switch (qp['lang']) {
      'de' => 'de',
      'en' => 'en',
      _ => null,
    };
    active = EmbedDemoConfig(demo: demo, embed: embed, themeMode: theme, localeCode: lang);
    return active;
  }

  /// Subscribes to theme/language `postMessage` updates from the host landing page.
  /// Returns a disposer callback.
  static VoidCallback listenHostUpdates({
    required void Function(ThemeMode mode) onTheme,
    required void Function(String lang) onLocale,
  }) => bridge.listenHostDemoMessages(onTheme: onTheme, onLocale: onLocale);
}

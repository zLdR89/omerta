import 'dart:io' show Platform;

import 'package:device_info_plus/device_info_plus.dart';
import 'package:flutter/foundation.dart';
import 'package:package_info_plus/package_info_plus.dart';

/// Static app/device facts used for pairing metadata and the User-Agent.
class AppInfo {
  AppInfo._();

  static String version = '0.0.0';
  static String model = '';
  static String deviceName = 'Omerta';

  /// Public sandbox demo URL, injected at build time:
  /// `--dart-define=OMERTA_DEMO_URL=https://demo.example.org`.
  static const demoUrl = String.fromEnvironment('OMERTA_DEMO_URL');

  static String get platform {
    if (kIsWeb) return 'other';
    if (Platform.isIOS) return 'ios';
    if (Platform.isAndroid) return 'android';
    return 'other';
  }

  static String get userAgent => 'omerta-mobile/$version ($platform)';

  static Future<void> load() async {
    try {
      final p = await PackageInfo.fromPlatform();
      version = p.version;
    } catch (_) {}
    try {
      final info = DeviceInfoPlugin();
      if (!kIsWeb && Platform.isIOS) {
        final i = await info.iosInfo;
        model = i.utsname.machine;
        deviceName = i.model;
      } else if (!kIsWeb && Platform.isAndroid) {
        final a = await info.androidInfo;
        model = '${a.manufacturer} ${a.model}';
        deviceName = a.model;
      }
    } catch (_) {}
  }
}

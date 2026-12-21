import 'package:flutter/foundation.dart';
import 'package:flutter/services.dart';
import 'package:material_ui/material_ui.dart';

import '../core/embed_demo.dart';

/// Material 3 window size classes.
enum WindowSize { compact, medium, expanded }

extension AdaptiveContext on BuildContext {
  WindowSize get windowSize {
    final w = MediaQuery.sizeOf(this).width;
    if (w < 600) return WindowSize.compact;
    if (w < 840) return WindowSize.medium;
    return WindowSize.expanded;
  }

  bool get isCompact => windowSize == WindowSize.compact;

  /// Apple platforms (and the landing-page iPhone mock frame) get Cupertino behaviour.
  bool get isApple {
    if (EmbedDemoConfig.active.embed) return true;
    final p = Theme.of(this).platform;
    return p == TargetPlatform.iOS || p == TargetPlatform.macOS;
  }

  bool get reduceMotion => MediaQuery.disableAnimationsOf(this);
}

/// Haptic feedback wrapper; no-op on platforms without haptics.
abstract final class Haptics {
  static bool enabled = true;

  static void selection() {
    if (enabled && !kIsWeb) HapticFeedback.selectionClick();
  }

  static void light() {
    if (enabled && !kIsWeb) HapticFeedback.lightImpact();
  }

  static void success() {
    if (enabled && !kIsWeb) HapticFeedback.mediumImpact();
  }

  static void warning() {
    if (enabled && !kIsWeb) HapticFeedback.heavyImpact();
  }
}

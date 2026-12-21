import 'dart:js_interop';
import 'dart:js_interop_unsafe';

import 'package:material_ui/material_ui.dart';

@JS('window')
external JSObject get _window;

VoidCallback listenHostDemoMessages({
  required void Function(ThemeMode mode) onTheme,
  required void Function(String lang) onLocale,
}) {
  final handler = ((JSObject event) {
    final data = event.getProperty<JSAny?>('data'.toJS);
    if (data == null || !data.isA<JSObject>()) return;
    final obj = data as JSObject;
    final type = obj.getProperty<JSAny?>('type'.toJS);
    if (type == null || !type.isA<JSString>() || (type as JSString).toDart != 'omerta-demo-config') return;

    final theme = obj.getProperty<JSAny?>('theme'.toJS);
    if (theme != null && theme.isA<JSString>()) {
      final v = (theme as JSString).toDart;
      if (v == 'light') onTheme(ThemeMode.light);
      if (v == 'dark') onTheme(ThemeMode.dark);
    }
    final lang = obj.getProperty<JSAny?>('lang'.toJS);
    if (lang != null && lang.isA<JSString>()) {
      final v = (lang as JSString).toDart;
      if (v == 'de' || v == 'en') onLocale(v);
    }
  }).toJS;

  _window.callMethod('addEventListener'.toJS, 'message'.toJS, handler);
  return () => _window.callMethod('removeEventListener'.toJS, 'message'.toJS, handler);
}

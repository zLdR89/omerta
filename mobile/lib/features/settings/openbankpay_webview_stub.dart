import 'package:material_ui/material_ui.dart';

bool get supportsNativeOpenbankPayWebView => false;

Future<List<Map<String, dynamic>>?> openNativeOpenbankPayWebView(
  BuildContext context, {
  required String portalUrl,
  required String title,
  required String waitingLabel,
  required String Function(int count) capturedLabel,
  required String syncLabel,
}) async => null;

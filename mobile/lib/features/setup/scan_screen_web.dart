import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../../ui/common.dart';

/// Web fallback for QR pairing: avoids bundling external WASM CDN loaders in web builds.
class ScanScreen extends StatelessWidget {
  const ScanScreen({super.key});

  @override
  Widget build(BuildContext context) {
    final l = context.l10n;
    return Scaffold(
      appBar: AppBar(title: Text(l.setupScan)),
      body: Center(
        child: Padding(
          padding: const EdgeInsets.all(24),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              Text(l.setupCameraError, textAlign: TextAlign.center),
              const SizedBox(height: 16),
              FilledButton(onPressed: () => context.pushReplacement('/setup/code'), child: Text(l.setupContinueCode)),
            ],
          ),
        ),
      ),
    );
  }
}

import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';
import 'package:mobile_scanner/mobile_scanner.dart';

import '../../core/pairing.dart';
import '../../theme/omerta_theme.dart';
import '../../ui/adaptive.dart';
import '../../ui/common.dart';

/// Camera QR scanner for the `omerta://pair` code shown in the web settings.
class ScanScreen extends StatefulWidget {
  const ScanScreen({super.key});
  @override
  State<ScanScreen> createState() => _ScanScreenState();
}

class _ScanScreenState extends State<ScanScreen> {
  final _controller = MobileScannerController(formats: const [BarcodeFormat.qrCode]);
  bool _handled = false;
  String? _hint;

  @override
  void dispose() {
    _controller.dispose();
    super.dispose();
  }

  void _onDetect(BarcodeCapture capture) {
    if (_handled) return;
    for (final b in capture.barcodes) {
      final raw = b.rawValue;
      if (raw == null) continue;
      final link = PairingLink.parse(raw);
      if (link == null) {
        setState(() => _hint = context.l10n.setupScanNotOmerta);
        continue;
      }
      _handled = true;
      Haptics.success();
      context.pushReplacement(
        Uri(path: '/setup/code', queryParameters: {'url': link.server.toString(), 'secret': link.secret}).toString(),
      );
      return;
    }
  }

  @override
  Widget build(BuildContext context) {
    // The camera view is always dark, so the screen uses the dark theme in both modes.
    return Theme(
      data: OmertaTheme.dark(),
      child: Builder(builder: _build),
    );
  }

  Widget _build(BuildContext context) {
    final l = context.l10n;
    final ink = context.colors.onSurface;
    return Scaffold(
      backgroundColor: context.colors.surface,
      appBar: AppBar(backgroundColor: Colors.transparent, foregroundColor: ink, title: Text(l.setupScan)),
      extendBodyBehindAppBar: true,
      body: Stack(
        fit: StackFit.expand,
        children: [
          MobileScanner(
            controller: _controller,
            onDetect: _onDetect,
            errorBuilder: (c, e) => Center(
              child: Padding(
                padding: const EdgeInsets.all(32),
                child: Text(
                  l.setupCameraError,
                  style: TextStyle(color: ink),
                  textAlign: TextAlign.center,
                ),
              ),
            ),
          ),
          Center(
            child: Container(
              width: 240,
              height: 240,
              decoration: BoxDecoration(
                borderRadius: BorderRadius.circular(28),
                border: Border.all(color: context.colors.primary, width: 3),
              ),
            ),
          ),
          Positioned(
            left: 24,
            right: 24,
            bottom: 48,
            child: Text(
              _hint ?? l.setupScanHint,
              textAlign: TextAlign.center,
              style: TextStyle(color: ink, fontWeight: FontWeight.w600, shadows: context.tokens.shadow),
            ),
          ),
        ],
      ),
    );
  }
}

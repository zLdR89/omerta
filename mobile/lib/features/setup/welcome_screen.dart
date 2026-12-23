import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../../core/app_info.dart';
import '../../core/pairing.dart';
import '../../theme/omerta_theme.dart';
import '../../ui/brand_mark.dart';
import '../../ui/common.dart';
import '../../ui/glass.dart';
import 'pairing_errors.dart';

/// First-run screen: scan the web QR code, enter server + code, or try the demo.
class WelcomeScreen extends ConsumerStatefulWidget {
  const WelcomeScreen({super.key});
  @override
  ConsumerState<WelcomeScreen> createState() => _WelcomeScreenState();
}

class _WelcomeScreenState extends ConsumerState<WelcomeScreen> {
  final _server = TextEditingController(text: webOrigin ?? '');
  String? _serverError;
  bool _demoBusy = false;

  @override
  void dispose() {
    _server.dispose();
    super.dispose();
  }

  void _continue() {
    final uri = normalizeServerUrl(_server.text);
    if (uri == null) {
      setState(() => _serverError = context.l10n.setupServerInvalid);
      return;
    }
    context.push(Uri(path: '/setup/code', queryParameters: {'url': uri.toString()}).toString());
  }

  Future<void> _demo() async {
    final l = context.l10n;
    var url = AppInfo.demoUrl;
    if (url.isEmpty) {
      final entered = await _askDemoUrl();
      if (entered == null || !mounted) return;
      url = entered;
    }
    final server = normalizeServerUrl(url);
    if (server == null) {
      toast(context, l.setupServerInvalid);
      return;
    }
    setState(() => _demoBusy = true);
    try {
      await ref
          .read(pairingServiceProvider)
          .pairDemo(server: server, deviceName: AppInfo.deviceName, keyPrompt: l.setupKeyPrompt);
    } on PairingFailure catch (e) {
      if (mounted) toast(context, pairingErrorText(context, e));
    } finally {
      if (mounted) setState(() => _demoBusy = false);
    }
  }

  Future<String?> _askDemoUrl() {
    final c = TextEditingController();
    return showDialog<String>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: Text(ctx.l10n.setupDemoTitle),
        content: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            Text(ctx.l10n.setupDemoUrlHint, style: ctx.text.bodySmall),
            const SizedBox(height: 12),
            TextField(
              controller: c,
              autofocus: true,
              keyboardType: TextInputType.url,
              autocorrect: false,
              textInputAction: TextInputAction.go,
              onSubmitted: (v) => Navigator.pop(ctx, v),
              decoration: InputDecoration(labelText: ctx.l10n.setupServerLabel, hintText: 'demo.example.org'),
            ),
          ],
        ),
        actions: [
          TextButton(onPressed: () => Navigator.pop(ctx), child: Text(ctx.l10n.cancel)),
          FilledButton(onPressed: () => Navigator.pop(ctx, c.text), child: Text(ctx.l10n.setupDemoStart)),
        ],
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final l = context.l10n;
    final cs = context.colors;
    return Scaffold(
      body: Stack(
        children: [
          const Positioned.fill(child: CanvasGlow()),
          SafeArea(
            child: Center(
              child: SingleChildScrollView(
                padding: const EdgeInsets.fromLTRB(24, 32, 24, 24),
                child: ConstrainedBox(
                  constraints: const BoxConstraints(maxWidth: 440),
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.stretch,
                    children: [
                      Row(
                        children: [
                          const BrandMark(size: 44),
                          const SizedBox(width: 12),
                          Text('Omerta', style: context.text.titleLarge?.copyWith(fontWeight: FontWeight.w800)),
                        ],
                      ),
                      const SizedBox(height: 36),
                      Semantics(header: true, child: Text(l.setupTitle, style: context.text.headlineMedium)),
                      const SizedBox(height: 10),
                      Text(
                        l.setupIntro,
                        style: context.text.bodyMedium?.copyWith(color: cs.onSurfaceVariant, height: 1.45),
                      ),
                      const SizedBox(height: 28),
                      GlassCard(
                        padding: const EdgeInsets.all(18),
                        child: Column(
                          crossAxisAlignment: CrossAxisAlignment.stretch,
                          children: [
                            FilledButton.icon(
                              onPressed: () => context.push('/setup/scan'),
                              icon: const Icon(Icons.qr_code_scanner_rounded),
                              label: Text(l.setupScan),
                            ),
                            const SizedBox(height: 12),
                            Text(l.setupScanHint, style: context.text.bodySmall?.copyWith(height: 1.4)),
                          ],
                        ),
                      ),
                      const SizedBox(height: 20),
                      Row(
                        children: [
                          Expanded(child: Divider(color: context.tokens.hairline)),
                          Padding(
                            padding: const EdgeInsets.symmetric(horizontal: 12),
                            child: Text(l.setupOrManual, style: context.text.bodySmall),
                          ),
                          Expanded(child: Divider(color: context.tokens.hairline)),
                        ],
                      ),
                      const SizedBox(height: 20),
                      TextField(
                        controller: _server,
                        keyboardType: TextInputType.url,
                        autocorrect: false,
                        textInputAction: TextInputAction.next,
                        onSubmitted: (_) => _continue(),
                        onChanged: (_) => setState(() => _serverError = null),
                        decoration: InputDecoration(
                          labelText: l.setupServerLabel,
                          hintText: 'finanzen.example.org',
                          prefixIcon: const Icon(Icons.dns_outlined),
                          errorText: _serverError,
                        ),
                      ),
                      const SizedBox(height: 12),
                      OutlinedButton(onPressed: _continue, child: Text(l.setupContinueCode)),
                      const SizedBox(height: 28),
                      TextButton.icon(
                        onPressed: _demoBusy ? null : _demo,
                        icon: _demoBusy ? const BrandSpinner(size: 18) : const Icon(Icons.play_circle_outline_rounded),
                        label: Text(l.setupDemo),
                      ),
                    ],
                  ),
                ),
              ),
            ),
          ),
        ],
      ),
    );
  }
}

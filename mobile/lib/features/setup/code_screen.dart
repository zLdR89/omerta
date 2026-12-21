import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../../core/app_info.dart';
import '../../core/pairing.dart';
import '../../theme/omerta_theme.dart';
import '../../ui/adaptive.dart';
import '../../ui/brand_mark.dart';
import '../../ui/common.dart';
import '../../ui/glass.dart';
import 'pairing_errors.dart';

/// Server address + 8-character pairing code (or a scanned QR secret) and the
/// device name shown later in the web device list.
class CodeEntryScreen extends ConsumerStatefulWidget {
  const CodeEntryScreen({super.key, this.initialServer, this.initialSecret});
  final String? initialServer;
  final String? initialSecret;

  @override
  ConsumerState<CodeEntryScreen> createState() => _CodeEntryScreenState();
}

class _CodeEntryScreenState extends ConsumerState<CodeEntryScreen> {
  late final _server = TextEditingController(text: widget.initialServer ?? '');
  final _code = TextEditingController();
  late final _name = TextEditingController(text: AppInfo.deviceName);
  String? _serverError;
  String? _codeError;
  bool _busy = false;

  bool get _hasSecret => (widget.initialSecret ?? '').isNotEmpty;

  @override
  void dispose() {
    _server.dispose();
    _code.dispose();
    _name.dispose();
    super.dispose();
  }

  Future<void> _pair() async {
    final l = context.l10n;
    final server = normalizeServerUrl(_server.text);
    final code = _hasSecret ? null : normalizePairingCode(_code.text);
    setState(() {
      _serverError = server == null ? l.setupServerInvalid : null;
      _codeError = !_hasSecret && code == null ? l.setupCodeInvalid : null;
    });
    if (server == null || (!_hasSecret && code == null)) return;
    setState(() => _busy = true);
    try {
      await ref
          .read(pairingServiceProvider)
          .pair(
            server: server,
            secret: _hasSecret ? widget.initialSecret : null,
            code: code,
            deviceName: _name.text,
            keyPrompt: l.setupKeyPrompt,
          );
      Haptics.success();
    } on PairingFailure catch (e) {
      Haptics.warning();
      if (mounted) toast(context, pairingErrorText(context, e));
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final l = context.l10n;
    return Scaffold(
      appBar: AppBar(title: Text(_hasSecret ? l.setupConfirmTitle : l.setupCodeTitle)),
      body: SafeArea(
        child: Align(
          alignment: Alignment.topCenter,
          child: SingleChildScrollView(
            padding: const EdgeInsets.fromLTRB(24, 8, 24, 24),
            child: ConstrainedBox(
              constraints: const BoxConstraints(maxWidth: 440),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  Text(
                    _hasSecret ? l.setupConfirmIntro : l.setupCodeIntro,
                    style: context.text.bodyMedium?.copyWith(color: context.colors.onSurfaceVariant, height: 1.45),
                  ),
                  const SizedBox(height: 20),
                  TextField(
                    controller: _server,
                    readOnly: _hasSecret,
                    keyboardType: TextInputType.url,
                    autocorrect: false,
                    decoration: InputDecoration(
                      labelText: l.setupServerLabel,
                      prefixIcon: const Icon(Icons.dns_outlined),
                      errorText: _serverError,
                    ),
                  ),
                  if (!_hasSecret) ...[
                    const SizedBox(height: 14),
                    TextField(
                      controller: _code,
                      autofocus: (widget.initialServer ?? '').isNotEmpty,
                      textCapitalization: TextCapitalization.characters,
                      autocorrect: false,
                      enableSuggestions: false,
                      maxLength: 9,
                      inputFormatters: [FilteringTextInputFormatter.allow(RegExp(r'[0-9A-Za-z\- ]'))],
                      style: dataStyle(context, size: 22, weight: FontWeight.w600).copyWith(letterSpacing: 3),
                      decoration: InputDecoration(
                        labelText: l.setupCodeLabel,
                        hintText: 'ABCD-2345',
                        errorText: _codeError,
                        counterText: '',
                      ),
                    ),
                  ],
                  const SizedBox(height: 14),
                  TextField(
                    controller: _name,
                    maxLength: 64,
                    decoration: InputDecoration(
                      labelText: l.setupDeviceName,
                      prefixIcon: const Icon(Icons.smartphone_rounded),
                      counterText: '',
                    ),
                  ),
                  const SizedBox(height: 16),
                  GlassCard(
                    child: Row(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Icon(Icons.fingerprint_rounded, color: context.colors.primary),
                        const SizedBox(width: 12),
                        Expanded(child: Text(l.setupKeyExplain, style: context.text.bodySmall?.copyWith(height: 1.4))),
                      ],
                    ),
                  ),
                  const SizedBox(height: 24),
                  FilledButton(
                    onPressed: _busy ? null : _pair,
                    child: _busy
                        ? BrandSpinner(
                            size: 20,
                            ringColor: context.colors.onPrimary,
                            innerColor: context.colors.onPrimary.withValues(alpha: 0.7),
                          )
                        : Text(l.setupPair),
                  ),
                ],
              ),
            ),
          ),
        ),
      ),
    );
  }
}

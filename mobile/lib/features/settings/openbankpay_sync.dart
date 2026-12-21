import 'dart:convert';

import 'package:file_picker/file_picker.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../../api/generated/models.dart';
import '../../core/api.dart';
import '../../data/providers.dart';
import '../../theme/omerta_theme.dart';
import '../../ui/adaptive.dart';
import '../../ui/admin.dart';
import '../../ui/common.dart';
import '../../ui/glass.dart';
import '../../ui/sheets.dart';
import 'openbankpay_webview.dart';

const openbankPayPortalUrl = 'https://kunden.openbankpay.com/amazon/login';

const openbankPayCaptureSnippet = r'''(() => {
  if (window.__omertaObp && window.__omertaObp.ui) {
    window.__omertaObp.ui.style.display = 'flex';
    return;
  }
  const SECRET_RE = /(token|secret|password|passwd|pin|authorization|cookie|session)/i;
  const scrub = (v, d = 0) => {
    if (d > 12 || v === null || typeof v !== 'object') return v;
    if (Array.isArray(v)) return v.map((x) => scrub(x, d + 1));
    const out = {};
    for (const [k, val] of Object.entries(v)) {
      if (SECRET_RE.test(k)) continue;
      out[k] = scrub(val, d + 1);
    }
    return out;
  };
  const state = (window.__omertaObp = {
    responses: [],
    add(url, body) {
      if (!body || typeof body !== 'object') return;
      let path = '';
      try { path = new URL(url, location.href).pathname; } catch { path = String(url || ''); }
      state.responses.push({ url: path, body: scrub(body) });
      update();
    },
  });
  const origFetch = window.fetch;
  window.fetch = async function (...args) {
    const res = await origFetch.apply(this, args);
    try {
      const ct = res.headers.get('content-type') || '';
      if (res.ok && ct.includes('json')) {
        const u = typeof args[0] === 'string' ? args[0] : (args[0] && args[0].url) || '';
        res.clone().json().then((j) => state.add(u, j)).catch(() => {});
      }
    } catch {}
    return res;
  };
  const origOpen = XMLHttpRequest.prototype.open;
  const origSend = XMLHttpRequest.prototype.send;
  XMLHttpRequest.prototype.open = function (m, u, ...rest) {
    this.__omertaUrl = u;
    return origOpen.call(this, m, u, ...rest);
  };
  XMLHttpRequest.prototype.send = function (...args) {
    this.addEventListener('load', () => {
      try {
        if (this.status >= 200 && this.status < 300 && typeof this.responseText === 'string') {
          const t = this.responseText.trim();
          if (t.startsWith('{') || t.startsWith('[')) state.add(this.__omertaUrl, JSON.parse(t));
        }
      } catch {}
    });
    return origSend.apply(this, args);
  };
  const payload = () => JSON.stringify({
    source: 'openbankpay-portal',
    captured_at: new Date().toISOString(),
    responses: state.responses,
  }, null, 2);
  const box = document.createElement('div');
  box.style.cssText = 'position:fixed;right:16px;bottom:16px;z-index:2147483647;display:flex;align-items:center;gap:8px;padding:10px 14px;border-radius:12px;background:#0f172a;color:#f8fafc;border:1px solid #10b981;font:600 13px/1.3 system-ui,sans-serif;box-shadow:0 10px 30px rgba(0,0,0,.35)';
  const label = document.createElement('span');
  const btnStyle = 'padding:5px 10px;border-radius:8px;border:0;cursor:pointer;font:600 12px system-ui,sans-serif;';
  const copyBtn = document.createElement('button');
  copyBtn.textContent = 'Copy JSON';
  copyBtn.style.cssText = btnStyle + 'background:#10b981;color:#052e16;';
  copyBtn.onclick = async () => {
    const text = payload();
    try { await navigator.clipboard.writeText(text); } catch {
      const ta = document.createElement('textarea'); ta.value = text;
      document.body.appendChild(ta); ta.select(); document.execCommand('copy'); ta.remove();
    }
    copyBtn.textContent = 'Copied!';
    setTimeout(() => (copyBtn.textContent = 'Copy JSON'), 1800);
  };
  const dlBtn = document.createElement('button');
  dlBtn.textContent = 'Download';
  dlBtn.style.cssText = btnStyle + 'background:#1e293b;color:#f8fafc;border:1px solid #475569;';
  dlBtn.onclick = () => {
    const a = document.createElement('a');
    a.href = URL.createObjectURL(new Blob([payload()], { type: 'application/json' }));
    a.download = 'openbankpay-capture.json';
    a.click();
  };
  const closeBtn = document.createElement('button');
  closeBtn.textContent = '×';
  closeBtn.style.cssText = btnStyle + 'background:transparent;color:#94a3b8;padding:2px 6px;';
  closeBtn.onclick = () => (box.style.display = 'none');
  const update = () => {
    label.textContent = state.responses.length
      ? 'Omerta: ' + state.responses.length + ' JSON'
      : 'Omerta bereit — Übersicht / Umsätze klicken';
  };
  box.append(label, copyBtn, dlBtn, closeBtn);
  document.body.appendChild(box);
  state.ui = box;
  update();
})();''';

OpenbankPayImportRequest buildOpenbankPayRequestFromJson(String rawJson, {String? cardLast4, String? currency}) {
  final decoded = jsonDecode(rawJson);
  final last4 = (cardLast4 != null && cardLast4.trim().isNotEmpty) ? cardLast4.trim() : null;
  if (decoded is Map) {
    final map = decoded.cast<String, dynamic>();
    if (map['responses'] is List) {
      final list = (map['responses'] as List)
          .map<Map<String, dynamic>>((e) => e is Map ? e.cast<String, dynamic>() : <String, dynamic>{'body': e})
          .toList();
      return OpenbankPayImportRequest(
        accountName: map['account_name'] is String ? map['account_name'] as String : null,
        cardLast4: last4 ?? (map['card_last4'] is String ? map['card_last4'] as String : null),
        currency: map['currency'] is String ? map['currency'] as String : currency,
        responses: list,
      );
    }
    return OpenbankPayImportRequest(cardLast4: last4, currency: currency, payload: map);
  }
  if (decoded is List) {
    return OpenbankPayImportRequest(
      cardLast4: last4,
      currency: currency,
      responses: [
        {'body': decoded},
      ],
    );
  }
  throw const FormatException('Expected JSON object or array');
}

/// Interactive Amazon Visa (Openbank Pay) sync:
/// - When the server's optional portal-sync sidecar is enabled, supports automated login,
///   opt-in AES-256-GCM encrypted credential storage, and SMS 2FA directly inside the sheet.
/// - Also supports native Android/iOS WebView capture and manual JSON paste/file upload.
Future<void> syncOpenbankPay(BuildContext context, WidgetRef ref) async {
  await showOmertaSheet<void>(
    context,
    initial: 0.9,
    detents: const [0.9, 0.94],
    builder: (ctx, scroll) => _OpenbankPaySyncSheet(scroll: scroll),
  );
}

class _OpenbankPaySyncSheet extends ConsumerStatefulWidget {
  const _OpenbankPaySyncSheet({required this.scroll});
  final ScrollController scroll;

  @override
  ConsumerState<_OpenbankPaySyncSheet> createState() => _OpenbankPaySyncSheetState();
}

class _OpenbankPaySyncSheetState extends ConsumerState<_OpenbankPaySyncSheet> {
  final _emailCtrl = TextEditingController();
  final _passcodeCtrl = TextEditingController();
  final _smsCtrl = TextEditingController();
  final _jsonCtrl = TextEditingController();
  final _last4Ctrl = TextEditingController();

  OpenbankPayStatusResponse? _status;
  bool _saveCreds = true;
  bool _showManual = false;
  String? _challengeId;
  String? _challengeText;
  bool _busy = false;
  String? _error;

  @override
  void initState() {
    super.initState();
    _loadStatus();
  }

  @override
  void dispose() {
    _emailCtrl.dispose();
    _passcodeCtrl.dispose();
    _smsCtrl.dispose();
    _jsonCtrl.dispose();
    _last4Ctrl.dispose();
    super.dispose();
  }

  Future<void> _loadStatus() async {
    final ws = ref.read(activeWorkspaceProvider);
    final api = ref.read(apiProvider);
    if (ws == null || api == null) return;
    try {
      final s = await api.getOpenbankPayStatus(ws.id);
      if (!mounted) return;
      setState(() {
        _status = s;
        if ((s.cardLast4 ?? '').isNotEmpty && _last4Ctrl.text.isEmpty) {
          _last4Ctrl.text = s.cardLast4!;
        }
      });
    } catch (_) {}
  }

  Future<void> _runAutomatedSync() async {
    final ws = ref.read(activeWorkspaceProvider);
    final api = ref.read(apiProvider);
    if (ws == null || api == null || _busy) return;
    final l = context.l10n;
    setState(() {
      _busy = true;
      _error = null;
      _challengeId = null;
    });
    try {
      final res = await runAdmin(
        context,
        ref,
        title: l.obpAutoTitle,
        action: () => api.syncOpenbankPay(
          ws.id,
          body: OpenbankPaySyncRequest(
            email: _emailCtrl.text.trim().isEmpty ? null : _emailCtrl.text.trim(),
            passcode: _passcodeCtrl.text.trim().isEmpty ? null : _passcodeCtrl.text.trim(),
            saveCredentials: _saveCreds,
            cardLast4: _last4Ctrl.text.trim().isEmpty ? null : _last4Ctrl.text.trim(),
          ),
        ),
      );
      if (!mounted || res == null) return;
      if (res.challengeRequired && (res.challengeId ?? '').isNotEmpty) {
        setState(() {
          _challengeId = res.challengeId;
          _challengeText = res.challengeText;
          _smsCtrl.clear();
        });
      } else {
        Haptics.success();
        refreshWorkspaceData(ref);
        toast(
          context,
          l.obpSyncResult(res.accountName ?? 'Amazon Visa', res.transactionsAdded ?? 0, res.transactionsUpdated ?? 0),
        );
        Navigator.pop(context);
      }
      await _loadStatus();
    } catch (e) {
      if (!mounted) return;
      final msg = describeError(context, e);
      setState(() => _error = msg.contains('portal_schema_changed') ? l.obpSchemaChanged : msg);
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  Future<void> _submit2FA() async {
    final ws = ref.read(activeWorkspaceProvider);
    final api = ref.read(apiProvider);
    final cid = _challengeId;
    final code = _smsCtrl.text.trim();
    if (ws == null || api == null || cid == null || code.isEmpty || _busy) return;
    final l = context.l10n;
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      final res = await runAdmin(
        context,
        ref,
        title: l.obpSmsTitle,
        action: () => api.submitOpenbankPay2fa(
          ws.id,
          body: OpenbankPay2FARequest(
            challengeId: cid,
            code: code,
            cardLast4: _last4Ctrl.text.trim().isEmpty ? null : _last4Ctrl.text.trim(),
          ),
        ),
      );
      if (!mounted || res == null) return;
      Haptics.success();
      refreshWorkspaceData(ref);
      toast(
        context,
        l.obpSyncResult(res.accountName ?? 'Amazon Visa', res.transactionsAdded ?? 0, res.transactionsUpdated ?? 0),
      );
      Navigator.pop(context);
    } catch (e) {
      if (!mounted) return;
      final msg = describeError(context, e);
      setState(() => _error = msg.contains('portal_schema_changed') ? l.obpSchemaChanged : msg);
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  Future<void> _disableAuto() async {
    final ws = ref.read(activeWorkspaceProvider);
    final api = ref.read(apiProvider);
    if (ws == null || api == null || _busy) return;
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      await runAdmin(
        context,
        ref,
        title: context.l10n.obpDisableAuto,
        action: () => api.configureOpenbankPay(ws.id, body: const OpenbankPayConfigureRequest(autoSyncEnabled: false)),
      );
      _emailCtrl.clear();
      _passcodeCtrl.clear();
      await _loadStatus();
    } catch (e) {
      if (mounted) setState(() => _error = describeError(context, e));
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  Future<void> _submitRequest(OpenbankPayImportRequest body) async {
    final ws = ref.read(activeWorkspaceProvider);
    final api = ref.read(apiProvider);
    if (ws == null || api == null || _busy) return;
    final l = context.l10n;
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      final res = await runAdmin(
        context,
        ref,
        title: l.obpSyncTitle,
        action: () => api.importOpenbankPayJson(
          ws.id,
          body: body,
          cardLast4: body.cardLast4,
          currency: body.currency ?? ws.defaultCurrency,
        ),
      );
      if (!mounted) return;
      if (res != null) {
        Haptics.success();
        refreshWorkspaceData(ref);
        toast(context, l.obpSyncResult(res.accountName, res.transactionsAdded, res.transactionsUpdated));
        Navigator.pop(context);
      }
    } catch (e) {
      if (!mounted) return;
      final msg = describeError(context, e);
      setState(() => _error = msg.contains('portal_schema_changed') ? l.obpSchemaChanged : msg);
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  Future<void> _openWebView() async {
    final l = context.l10n;
    final ws = ref.read(activeWorkspaceProvider);
    final captured = await openNativeOpenbankPayWebView(
      context,
      portalUrl: openbankPayPortalUrl,
      title: l.obpSyncTitle,
      waitingLabel: l.obpWaitingForLogin,
      capturedLabel: l.obpCapturedCount,
      syncLabel: l.obpSyncButton,
    );
    if (captured == null || captured.isEmpty || !mounted) return;
    await _submitRequest(
      OpenbankPayImportRequest(
        cardLast4: _last4Ctrl.text.trim().isEmpty ? null : _last4Ctrl.text.trim(),
        currency: ws?.defaultCurrency ?? 'EUR',
        responses: captured,
      ),
    );
  }

  Future<void> _pickFile() async {
    try {
      final file = await FilePicker.pickFile(type: FileType.custom, allowedExtensions: ['json']);
      if (file == null || !mounted) return;
      final bytes = await file.xFile.readAsBytes();
      final text = utf8.decode(bytes);
      setState(() => _jsonCtrl.text = text);
      await _submitRawJson(text);
    } catch (e) {
      if (mounted) setState(() => _error = describeError(context, e));
    }
  }

  Future<void> _submitRawJson(String raw) async {
    final ws = ref.read(activeWorkspaceProvider);
    final trimmed = raw.trim();
    if (trimmed.isEmpty) return;
    try {
      final req = buildOpenbankPayRequestFromJson(
        trimmed,
        cardLast4: _last4Ctrl.text.trim(),
        currency: ws?.defaultCurrency ?? 'EUR',
      );
      await _submitRequest(req);
    } catch (e) {
      if (mounted) setState(() => _error = describeError(context, e));
    }
  }

  Future<void> _copy(String value) async {
    await Clipboard.setData(ClipboardData(text: value));
    if (mounted) toast(context, context.l10n.copied);
  }

  @override
  Widget build(BuildContext context) {
    final l = context.l10n;
    final sidecarEnabled = _status?.portalSyncEnabled == true;
    final sidecarHealthy = _status?.sidecarHealthy == true;
    final hasCreds = _status?.hasCredentials == true;
    final showManual = !sidecarEnabled || _showManual;

    return ListView(
      controller: widget.scroll,
      padding: const EdgeInsets.fromLTRB(20, 0, 20, 24),
      children: [
        Text(l.obpSyncTitle, style: context.text.titleLarge),
        const SizedBox(height: 6),
        Text(l.obpPortalNote, style: context.text.bodySmall),
        if (_error != null) ...[
          const SizedBox(height: 12),
          GlassCard(
            child: Text(_error!, style: context.text.bodySmall?.copyWith(color: context.tokens.critical)),
          ),
        ],
        if (sidecarEnabled) ...[
          const SizedBox(height: 16),
          GlassCard(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                Text(l.obpAutoTitle, style: context.text.titleSmall),
                const SizedBox(height: 4),
                Text(l.obpAutoSubtitle, style: context.text.bodySmall),
                const SizedBox(height: 12),
                if (_challengeId == null) ...[
                  TextField(
                    controller: _emailCtrl,
                    keyboardType: TextInputType.emailAddress,
                    autocorrect: false,
                    decoration: InputDecoration(labelText: hasCreds ? '${l.obpEmail} (saved)' : l.obpEmail),
                  ),
                  const SizedBox(height: 10),
                  TextField(
                    controller: _passcodeCtrl,
                    obscureText: true,
                    keyboardType: TextInputType.number,
                    decoration: InputDecoration(labelText: hasCreds ? '${l.obpPasscode} (saved)' : l.obpPasscode),
                  ),
                  const SizedBox(height: 8),
                  SwitchListTile.adaptive(
                    contentPadding: EdgeInsets.zero,
                    value: _saveCreds,
                    onChanged: (v) => setState(() => _saveCreds = v),
                    title: Text(l.obpSaveCredentials, style: context.text.bodySmall),
                  ),
                  const SizedBox(height: 8),
                  FilledButton.icon(
                    onPressed: _busy || !sidecarHealthy ? null : _runAutomatedSync,
                    icon: const Icon(Icons.sync_rounded, size: 18),
                    label: Text(_busy ? l.loading : l.obpAutoSyncNow),
                  ),
                  if (hasCreds) ...[
                    const SizedBox(height: 6),
                    TextButton(
                      style: TextButton.styleFrom(foregroundColor: context.tokens.critical),
                      onPressed: _busy ? null : _disableAuto,
                      child: Text(l.obpDisableAuto),
                    ),
                  ],
                ] else ...[
                  Text(l.obpSmsTitle, style: context.text.titleSmall),
                  if ((_challengeText ?? '').isNotEmpty) ...[
                    const SizedBox(height: 4),
                    Text(_challengeText!, style: context.text.bodySmall),
                  ],
                  const SizedBox(height: 10),
                  TextField(
                    controller: _smsCtrl,
                    keyboardType: TextInputType.number,
                    decoration: InputDecoration(labelText: l.obpSmsCode),
                  ),
                  const SizedBox(height: 12),
                  FilledButton(onPressed: _busy ? null : _submit2FA, child: Text(_busy ? l.loading : l.confirm)),
                ],
              ],
            ),
          ),
          const SizedBox(height: 8),
          TextButton.icon(
            onPressed: () => setState(() => _showManual = !_showManual),
            icon: Icon(_showManual ? Icons.expand_less_rounded : Icons.expand_more_rounded, size: 18),
            label: Text(l.obpManualFallback),
          ),
        ],
        if (showManual) ...[
          if (supportsNativeOpenbankPayWebView) ...[
            const SizedBox(height: 12),
            FilledButton.icon(
              onPressed: _busy ? null : _openWebView,
              icon: const Icon(Icons.credit_card_rounded, size: 18),
              label: Text(l.obpOpenWebView),
            ),
            const SizedBox(height: 12),
          ],
          const SizedBox(height: 8),
          Wrap(
            spacing: 8,
            runSpacing: 8,
            children: [
              OutlinedButton.icon(
                onPressed: () => _copy(openbankPayPortalUrl),
                icon: const Icon(Icons.link_rounded, size: 16),
                label: Text(l.obpCopyPortalUrl),
              ),
              OutlinedButton.icon(
                onPressed: () => _copy(openbankPayCaptureSnippet),
                icon: const Icon(Icons.code_rounded, size: 16),
                label: Text(l.obpCopySnippet),
              ),
              OutlinedButton.icon(
                onPressed: _busy ? null : _pickFile,
                icon: const Icon(Icons.upload_file_rounded, size: 16),
                label: Text(l.obpPickJsonFile),
              ),
            ],
          ),
          const SizedBox(height: 14),
          TextField(
            controller: _jsonCtrl,
            minLines: 4,
            maxLines: 8,
            autocorrect: false,
            decoration: InputDecoration(labelText: l.obpPasteJson, alignLabelWithHint: true),
            style: dataStyle(context, size: 12, weight: FontWeight.w400),
          ),
          const SizedBox(height: 12),
          TextField(
            controller: _last4Ctrl,
            maxLength: 4,
            keyboardType: TextInputType.number,
            decoration: InputDecoration(labelText: l.obpCardLast4, counterText: ''),
          ),
          const SizedBox(height: 16),
          FilledButton(
            onPressed: _busy ? null : () => _submitRawJson(_jsonCtrl.text),
            child: Text(_busy ? l.loading : l.obpSyncButton),
          ),
        ],
      ],
    );
  }
}

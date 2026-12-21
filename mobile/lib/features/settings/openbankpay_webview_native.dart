import 'dart:convert';
import 'dart:io';

import 'package:material_ui/material_ui.dart';
import 'package:webview_flutter/webview_flutter.dart';

bool get supportsNativeOpenbankPayWebView => Platform.isAndroid || Platform.isIOS;

const _webViewBridgeScript = r'''
(() => {
  if (window.__omertaBridgeInstalled) return;
  window.__omertaBridgeInstalled = true;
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
  const emit = (url, body) => {
    if (!body || typeof body !== 'object' || !window.OmertaPortalBridge) return;
    let path = '';
    try { path = new URL(url, location.href).pathname; } catch { path = String(url || ''); }
    try {
      window.OmertaPortalBridge.postMessage(JSON.stringify({ url: path, body: scrub(body) }));
    } catch {}
  };
  const origFetch = window.fetch;
  window.fetch = async function (...args) {
    const res = await origFetch.apply(this, args);
    try {
      const ct = res.headers.get('content-type') || '';
      if (res.ok && ct.includes('json')) {
        const u = typeof args[0] === 'string' ? args[0] : (args[0] && args[0].url) || '';
        res.clone().json().then((j) => emit(u, j)).catch(() => {});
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
          if (t.startsWith('{') || t.startsWith('[')) emit(this.__omertaUrl, JSON.parse(t));
        }
      } catch {}
    });
    return origSend.apply(this, args);
  };
})();
''';

Future<List<Map<String, dynamic>>?> openNativeOpenbankPayWebView(
  BuildContext context, {
  required String portalUrl,
  required String title,
  required String waitingLabel,
  required String Function(int count) capturedLabel,
  required String syncLabel,
}) {
  return Navigator.of(context, rootNavigator: true).push<List<Map<String, dynamic>>>(
    MaterialPageRoute<List<Map<String, dynamic>>>(
      fullscreenDialog: true,
      builder: (_) => _OpenbankPayWebViewPage(
        portalUrl: portalUrl,
        title: title,
        waitingLabel: waitingLabel,
        capturedLabel: capturedLabel,
        syncLabel: syncLabel,
      ),
    ),
  );
}

class _OpenbankPayWebViewPage extends StatefulWidget {
  const _OpenbankPayWebViewPage({
    required this.portalUrl,
    required this.title,
    required this.waitingLabel,
    required this.capturedLabel,
    required this.syncLabel,
  });

  final String portalUrl;
  final String title;
  final String waitingLabel;
  final String Function(int count) capturedLabel;
  final String syncLabel;

  @override
  State<_OpenbankPayWebViewPage> createState() => _OpenbankPayWebViewPageState();
}

class _OpenbankPayWebViewPageState extends State<_OpenbankPayWebViewPage> {
  late final WebViewController _controller;
  final List<Map<String, dynamic>> _captured = [];
  bool _loading = true;

  @override
  void initState() {
    super.initState();
    _controller = WebViewController()
      ..setJavaScriptMode(JavaScriptMode.unrestricted)
      ..addJavaScriptChannel(
        'OmertaPortalBridge',
        onMessageReceived: (msg) {
          try {
            final decoded = jsonDecode(msg.message);
            if (decoded is Map) {
              setState(() => _captured.add(decoded.cast<String, dynamic>()));
            }
          } catch (_) {}
        },
      )
      ..setNavigationDelegate(
        NavigationDelegate(
          onPageStarted: (_) {
            if (mounted) setState(() => _loading = true);
            _controller.runJavaScript(_webViewBridgeScript);
          },
          onPageFinished: (_) {
            if (mounted) setState(() => _loading = false);
            _controller.runJavaScript(_webViewBridgeScript);
          },
        ),
      )
      ..loadRequest(Uri.parse(widget.portalUrl));
  }

  @override
  Widget build(BuildContext context) {
    final hasData = _captured.isNotEmpty;
    return Scaffold(
      appBar: AppBar(
        title: Text(widget.title),
        actions: [IconButton(onPressed: () => _controller.reload(), icon: const Icon(Icons.refresh_rounded))],
      ),
      body: Column(
        children: [
          if (_loading) const LinearProgressIndicator(minHeight: 2),
          Expanded(child: WebViewWidget(controller: _controller)),
          SafeArea(
            top: false,
            child: Container(
              padding: const EdgeInsets.fromLTRB(16, 10, 16, 12),
              decoration: BoxDecoration(
                color: Theme.of(context).colorScheme.surfaceContainerHighest,
                border: Border(top: BorderSide(color: Theme.of(context).dividerColor)),
              ),
              child: Row(
                children: [
                  Expanded(
                    child: Text(
                      hasData ? widget.capturedLabel(_captured.length) : widget.waitingLabel,
                      style: Theme.of(context).textTheme.bodySmall,
                    ),
                  ),
                  const SizedBox(width: 12),
                  FilledButton(
                    onPressed: hasData
                        ? () => Navigator.pop(context, List<Map<String, dynamic>>.from(_captured))
                        : null,
                    child: Text(widget.syncLabel),
                  ),
                ],
              ),
            ),
          ),
        ],
      ),
    );
  }
}

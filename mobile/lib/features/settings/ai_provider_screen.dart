import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../../api/generated/models.dart';
import '../../api/transport.dart';
import '../../core/api.dart';
import '../../data/ai.dart';
import '../../data/providers.dart';
import '../../theme/omerta_theme.dart';
import '../../ui/admin.dart';
import '../../ui/bits.dart';
import '../../ui/common.dart';
import '../../ui/glass.dart';
import '../../ui/page.dart';
import '../../ui/sheets.dart';

final aiSettingsProvider = FutureProvider.autoDispose<AISettings>((ref) => ref.api.getAISettings());

/// Instance admin: which language model the server uses. Works on the unsaved form, like the web.
class AiProviderScreen extends ConsumerWidget {
  const AiProviderScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final settings = ref.watch(aiSettingsProvider);
    return OmertaPage(
      title: context.l10n.aiProviderTitle,
      slivers: [
        SliverBox(
          AsyncBody<AISettings>(
            value: settings,
            onRetry: () => ref.invalidate(aiSettingsProvider),
            builder: (s) => _ProviderForm(saved: s),
          ),
        ),
      ],
    );
  }
}

const _custom = 'openai_compatible';
const _providers = [_custom, 'openai', 'anthropic', 'gemini'];
const _modelExamples = {
  _custom: 'llama3.1:8b',
  'openai': 'gpt-…',
  'anthropic': 'claude-haiku-5-5',
  'gemini': 'gemini-…',
};

class _ProviderForm extends ConsumerStatefulWidget {
  const _ProviderForm({required this.saved});
  final AISettings saved;
  @override
  ConsumerState<_ProviderForm> createState() => _ProviderFormState();
}

class _ProviderFormState extends ConsumerState<_ProviderForm> {
  late AISettings _saved;
  late bool _enabled;
  late String _provider;
  late String _pii;
  final _url = TextEditingController();
  final _key = TextEditingController();
  final _model = TextEditingController();
  final _prompt = TextEditingController();
  bool _removeKey = false;
  bool _outside = false;
  bool _outsideConfirmed = false;
  bool _busy = false;
  String _error = '';
  String _message = '';

  @override
  void initState() {
    super.initState();
    _show(widget.saved);
  }

  @override
  void dispose() {
    for (final c in [_url, _key, _model, _prompt]) {
      c.dispose();
    }
    super.dispose();
  }

  void _show(AISettings s) {
    _saved = s;
    _enabled = s.piiMode != 'disabled';
    _provider = s.provider;
    _pii = s.piiMode == 'disabled' ? 'strict' : s.piiMode;
    _url.text = s.provider == _custom ? s.baseUrl : '';
    _key.clear();
    _model.text = s.model;
    _prompt.text = s.categoryPrompt.isEmpty ? s.defaultCategoryPrompt : s.categoryPrompt;
    _removeKey = false;
    _outside = _outsideConfirmed = s.outsideConfirmed ?? false;
  }

  bool get _isCustom => _provider == _custom;
  bool get _keyStored =>
      _saved.hasApiKey &&
      !_removeKey &&
      _saved.provider == _provider &&
      (!_isCustom || _saved.baseUrl == _url.text.trim());

  /// The confirmation counts for one address and one amount of data.
  void _resetTarget() => _outside = _outsideConfirmed = false;

  AISettingsRequest _request({required bool enabled}) {
    final prompt = _prompt.text.trim();
    final key = _key.text.trim();
    return AISettingsRequest(
      provider: _provider,
      baseUrl: _isCustom ? _url.text.trim() : '',
      model: _model.text.trim(),
      apiKey: key.isNotEmpty ? key : (_removeKey ? '' : null),
      piiMode: enabled ? _pii : 'disabled',
      categoryPrompt: prompt == _saved.defaultCategoryPrompt.trim() ? '' : prompt,
      outsideConfirmed: _outsideConfirmed ? true : null,
    );
  }

  /// Runs a request; [apply] gets the answer and returns the message to show. A refusal is
  /// explained next to the form, a missing elevation is left to [runAdmin].
  Future<void> _run<T extends Object>(String title, Future<T> Function() request, String Function(T) apply) async {
    FocusScope.of(context).unfocus();
    setState(() {
      _busy = true;
      _error = _message = '';
    });
    ApiException? refused;
    final r = await runAdmin<(T?,)>(
      context,
      ref,
      title: title,
      action: () async {
        try {
          return (await request(),);
        } on ApiException catch (e) {
          if (e.needsElevation) rethrow;
          refused = e;
          return (null,);
        }
      },
    );
    if (!mounted) return;
    setState(() {
      _busy = false;
      if (refused?.status == 409) {
        _outside = true;
      } else if (refused != null) {
        _error = aiError(context, refused!);
      } else if (r?.$1 case final T value) {
        _message = apply(value);
      }
    });
  }

  String _applySettings(AISettings s, String message) {
    _show(s);
    ref.invalidate(systemStatusProvider);
    return message;
  }

  Future<void> _models() async {
    final l = context.l10n;
    var models = const <String>[];
    await _run(l.aiLoadModels, () => ref.read(apiProvider)!.listAIModels(body: _request(enabled: true)), (r) {
      models = r.models;
      return models.isEmpty ? l.aiNoModels : '';
    });
    if (models.isEmpty || !mounted) return;
    final picked = await showOmertaSheet<String>(
      context,
      builder: (ctx, scroll) => ListView(
        controller: scroll,
        padding: const EdgeInsets.fromLTRB(16, 0, 16, 24),
        children: [
          for (final m in models)
            ListTile(
              title: Text(m, style: dataStyle(ctx, size: 13)),
              trailing: m == _model.text ? Icon(Icons.check_rounded, color: ctx.colors.primary) : null,
              onTap: () => Navigator.pop(ctx, m),
            ),
        ],
      ),
    );
    if (picked != null && mounted) setState(() => _model.text = picked);
  }

  @override
  Widget build(BuildContext context) {
    final l = context.l10n;
    final api = ref.watch(apiProvider);
    final status = ref.watch(systemStatusProvider).value;
    final demo = status?.demoMode == true || status?.demoSandbox == true;
    final off = demo || _busy || api == null;
    final ready =
        _model.text.trim().isNotEmpty &&
        (_isCustom ? _url.text.trim().isNotEmpty : _keyStored || _key.text.trim().isNotEmpty);
    void redraw(String _) => setState(() {});
    return GlassCard(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Text(l.aiProviderHint, style: context.text.bodySmall),
          if (_saved.source == 'environment') ...[
            const SizedBox(height: 10),
            Align(
              alignment: Alignment.centerLeft,
              child: StatusPill(l.aiFromEnvironment, tone: Tone.info),
            ),
          ],
          SwitchListTile.adaptive(
            contentPadding: EdgeInsets.zero,
            title: Text(l.aiUse),
            value: _enabled,
            onChanged: off ? null : (v) => setState(() => _enabled = v),
          ),
          DropdownButtonFormField<String>(
            key: ValueKey('provider $_provider'),
            isExpanded: true,
            initialValue: _provider,
            decoration: InputDecoration(labelText: l.aiProvider),
            items: [
              for (final p in _providers)
                DropdownMenuItem(
                  value: p,
                  child: Text(l.aiProviderName(p), overflow: TextOverflow.ellipsis),
                ),
            ],
            onChanged: off
                ? null
                : (p) => setState(() {
                    if (p == null || p == _provider) return;
                    _provider = p;
                    _model.text = p == _saved.provider ? _saved.model : '';
                    _key.clear();
                    _removeKey = false;
                    if (!_isCustom) _pii = 'strict';
                    _resetTarget();
                  }),
          ),
          if (_isCustom) ...[
            const SizedBox(height: 14),
            TextField(
              controller: _url,
              enabled: !off,
              autocorrect: false,
              keyboardType: TextInputType.url,
              decoration: InputDecoration(
                labelText: l.aiBaseUrl,
                hintText: 'http://192.0.2.10:11434/v1',
                helperText: l.aiBaseUrlHint,
              ),
              onChanged: (_) => setState(_resetTarget),
            ),
          ],
          const SizedBox(height: 14),
          TextField(
            controller: _key,
            enabled: !off,
            obscureText: true,
            autocorrect: false,
            enableSuggestions: false,
            decoration: InputDecoration(
              labelText: l.aiApiKey,
              helperText: _keyStored ? l.aiKeyStored : (_isCustom ? l.aiKeyOptional : null),
              helperMaxLines: 2,
            ),
            onChanged: redraw,
          ),
          if (_keyStored && _isCustom)
            Align(
              alignment: Alignment.centerLeft,
              child: TextButton(
                onPressed: off ? null : () => setState(() => _removeKey = true),
                child: Text(l.aiRemoveKey),
              ),
            ),
          const SizedBox(height: 14),
          TextField(
            controller: _model,
            enabled: !off,
            autocorrect: false,
            decoration: InputDecoration(
              labelText: l.aiModel,
              hintText: _modelExamples[_provider],
              helperText: l.aiRecommendation,
              helperMaxLines: 4,
              suffixIcon: IconButton(
                tooltip: l.aiLoadModels,
                onPressed: off ? null : _models,
                icon: const Icon(Icons.format_list_bulleted_rounded),
              ),
            ),
            onChanged: redraw,
          ),
          const SizedBox(height: 14),
          DropdownButtonFormField<String>(
            key: ValueKey('pii $_provider $_pii'),
            isExpanded: true,
            initialValue: _pii,
            decoration: InputDecoration(labelText: l.aiDataSent),
            items: [
              for (final p in _isCustom ? const ['strict', 'balanced', 'full'] : const ['strict'])
                DropdownMenuItem(
                  value: p,
                  child: Text(l.aiDataSentName(p), overflow: TextOverflow.ellipsis),
                ),
            ],
            onChanged: off
                ? null
                : (p) => setState(() {
                    if (p == null || p == _pii) return;
                    _pii = p;
                    _resetTarget();
                  }),
          ),
          const SizedBox(height: 6),
          Text(_isCustom ? l.aiPrivacyHint : l.aiCloudStrict, style: context.text.bodySmall),
          if (_pii == 'full') ...[
            const SizedBox(height: 6),
            Text(l.aiFullWarning, style: context.text.bodySmall?.copyWith(color: context.tokens.warning)),
          ],
          const SizedBox(height: 14),
          TextField(
            controller: _prompt,
            enabled: !off,
            minLines: 3,
            maxLines: 8,
            maxLength: 4000,
            decoration: InputDecoration(labelText: l.aiPrompt, helperText: l.aiPromptHint, helperMaxLines: 5),
            onChanged: redraw,
          ),
          if (_prompt.text.trim() != _saved.defaultCategoryPrompt.trim())
            Align(
              alignment: Alignment.centerLeft,
              child: TextButton(
                onPressed: off ? null : () => setState(() => _prompt.text = _saved.defaultCategoryPrompt),
                child: Text(l.aiPromptReset),
              ),
            ),
          if (_outside) ...[
            const SizedBox(height: 10),
            Material(
              color: context.tokens.warningFill,
              borderRadius: BorderRadius.circular(12),
              child: Padding(
                padding: const EdgeInsets.all(12),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    Text(l.aiOutsideTitle, style: context.text.titleSmall),
                    const SizedBox(height: 6),
                    Text(l.aiOutsideText, style: context.text.bodySmall),
                    CheckboxListTile.adaptive(
                      contentPadding: EdgeInsets.zero,
                      controlAffinity: ListTileControlAffinity.leading,
                      title: Text(l.aiOutsideConfirm, style: context.text.bodySmall),
                      value: _outsideConfirmed,
                      onChanged: off ? null : (v) => setState(() => _outsideConfirmed = v ?? false),
                    ),
                  ],
                ),
              ),
            ),
          ],
          if (_error.isNotEmpty) ...[const SizedBox(height: 12), AiErrorText(_error)],
          if (_message.isNotEmpty) ...[
            const SizedBox(height: 12),
            Semantics(
              liveRegion: true,
              child: Text(_message, style: context.text.bodyMedium?.copyWith(color: context.tokens.positive)),
            ),
          ],
          const SizedBox(height: 16),
          FilledButton(
            onPressed: off || (_enabled && !ready)
                ? null
                : () => _run(
                    l.aiProviderTitle,
                    () => api.updateAISettings(body: _request(enabled: _enabled)),
                    (s) => _applySettings(s, l.aiProviderSaved),
                  ),
            child: Text(l.save),
          ),
          const SizedBox(height: 8),
          OutlinedButton.icon(
            onPressed: off || !ready
                ? null
                : () => _run(
                    l.aiTest,
                    () => api.testAISettings(body: _request(enabled: true)),
                    (r) => l.aiTestOk(r.categoryName, (r.durationMs / 1000).toStringAsFixed(1)),
                  ),
            icon: const Icon(Icons.power_rounded, size: 18),
            label: Text(_busy ? l.loading : l.aiTest),
          ),
          if (_saved.source == 'settings')
            TextButton(
              onPressed: off
                  ? null
                  : () async {
                      if (!await confirmAction(
                        context,
                        title: l.aiRemove,
                        confirmLabel: l.aiRemove,
                        destructive: true,
                      )) {
                        return;
                      }
                      if (!context.mounted) return;
                      await _run(l.aiRemove, () => api.deleteAISettings(), (s) => _applySettings(s, l.aiRemoved));
                    },
              child: Text(l.aiRemove),
            ),
          if (demo) ...[
            const SizedBox(height: 8),
            Text(l.aiDemoNote, style: context.text.bodySmall?.copyWith(color: context.tokens.warning)),
          ],
        ],
      ),
    );
  }
}

import 'dart:convert';
import 'dart:typed_data';

import 'package:file_picker/file_picker.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../../api/generated/models.dart';
import '../../core/api.dart';
import '../../core/clock.dart';
import '../../core/format.dart';
import '../../data/providers.dart';
import '../../theme/omerta_theme.dart';
import '../../ui/admin.dart';
import '../../ui/bits.dart';
import '../../ui/common.dart';
import '../../ui/glass.dart';
import '../../ui/page.dart';
import '../../ui/sheets.dart';

enum ImportKind { bankCsv, finanzguru, portfolioCsv, backup }

/// Import (bank CSV, Finanzguru XLSX, portfolio CSV, backup), export and
/// account merging. Every import is an admin action (biometric elevation).
class ImportScreen extends ConsumerStatefulWidget {
  const ImportScreen({super.key});
  @override
  ConsumerState<ImportScreen> createState() => _ImportScreenState();
}

class _ImportScreenState extends ConsumerState<ImportScreen> {
  String? _lastResult;

  Future<PlatformFile?> _pick(List<String> extensions) async {
    try {
      return await FilePicker.pickFile(type: FileType.custom, allowedExtensions: extensions);
    } catch (e) {
      if (mounted) toast(context, describeError(context, e));
      return null;
    }
  }

  Future<void> _import(ImportKind kind) async {
    final l = context.l10n;
    final ext = switch (kind) {
      ImportKind.bankCsv || ImportKind.portfolioCsv => ['csv', 'txt'],
      ImportKind.finanzguru => ['xlsx'],
      ImportKind.backup => ['json'],
    };
    final file = await _pick(ext);
    if (file == null || !mounted) return;
    final Uint8List bytes = await file.xFile.readAsBytes();
    if (!mounted) return;
    final ws = ref.read(activeWorkspaceProvider)!;
    final api = ref.read(apiProvider)!;
    String? accountName;
    if (kind == ImportKind.bankCsv) {
      accountName = await promptText(
        context,
        title: l.importAccountName,
        label: l.importAccountNameHint,
        confirmLabel: l.importStart,
        initial: file.name.replaceAll(RegExp(r'\.[^.]+$'), ''),
      );
      if (accountName == null || !mounted) return;
    }
    if (kind == ImportKind.backup) {
      final WorkspaceBackup backup;
      try {
        backup = WorkspaceBackup.fromJson(jsonDecode(utf8.decode(bytes)) as Map<String, dynamic>);
      } catch (_) {
        toast(context, l.importBackupInvalid);
        return;
      }
      final preview = await runAdmin(
        context,
        ref,
        title: l.importBackupCheck,
        subject: file.name,
        action: () => api.importWorkspaceBackup(ws.id, body: backup, dryRun: true),
      );
      if (preview == null || !mounted) return;
      final ok = await confirmAction(
        context,
        title: l.importBackupConfirm,
        message: _restoreSummary(preview),
        confirmLabel: l.importStart,
        destructive: true,
      );
      if (!ok || !mounted) return;
      final r = await runAdmin(
        context,
        ref,
        title: l.importBackup,
        subject: file.name,
        action: () => api.importWorkspaceBackup(ws.id, body: backup),
      );
      if (r != null) _done(_restoreSummary(r));
      return;
    }
    if (kind == ImportKind.finanzguru) {
      final preview = await runAdmin(
        context,
        ref,
        title: l.importPreviewTitle,
        subject: file.name,
        action: () => api.importFinanzguruXlsx(ws.id, body: bytes, currency: ws.defaultCurrency, dryRun: true),
      );
      if (preview == null || !mounted) return;
      final ok = await confirmAction(
        context,
        title: l.importPreviewTitle,
        message: l.importPreview(preview.transactionsAdded, preview.transactionsUpdated, preview.categoriesAdded ?? 0),
        confirmLabel: l.importStart,
      );
      if (!ok || !mounted) return;
    }
    final title = switch (kind) {
      ImportKind.bankCsv => l.importBankCsv,
      ImportKind.finanzguru => l.importFinanzguru,
      ImportKind.portfolioCsv => l.importPortfolio,
      ImportKind.backup => l.importBackup,
    };
    final summary = await runAdmin<String>(
      context,
      ref,
      title: title,
      subject: file.name,
      action: () async {
        switch (kind) {
          case ImportKind.bankCsv:
            final r = await api.importCsv(
              ws.id,
              body: CsvImportRequest(csv: _decode(bytes), accountName: accountName, currency: ws.defaultCurrency),
            );
            return l.importCsvResult(r.transactionsAdded, r.transactionsUpdated);
          case ImportKind.finanzguru:
            final r = await api.importFinanzguruXlsx(ws.id, body: bytes, currency: ws.defaultCurrency);
            return l.importCsvResult(r.transactionsAdded, r.transactionsUpdated);
          case ImportKind.portfolioCsv:
            final r = await api.importPortfolioCsv(
              ws.id,
              body: PortfolioCsvImportRequest(csv: _decode(bytes), currency: ws.defaultCurrency),
            );
            return l.importPortfolioResult(r.positionsImported);
          case ImportKind.backup:
            return '';
        }
      },
    );
    if (summary != null) _done(summary);
  }

  String _restoreSummary(RestoreResult r) =>
      context.l10n.importBackupResult(r.transactionsAdded, r.accountsRestored, r.contractsRestored);

  /// Bank exports are UTF-8 or Latin-1 (older German banks); never fail on encoding.
  static String _decode(Uint8List bytes) {
    try {
      return utf8.decode(bytes);
    } on FormatException {
      return latin1.decode(bytes);
    }
  }

  void _done(String summary) {
    refreshWorkspaceData(ref);
    setState(() => _lastResult = summary);
    toast(context, summary);
  }

  Future<void> _export({required bool backup}) async {
    final l = context.l10n;
    final ws = ref.read(activeWorkspaceProvider)!;
    final api = ref.read(apiProvider)!;
    final stamp = Dates.iso(AppClock.now());
    final data = await runAdmin<Uint8List>(
      context,
      ref,
      title: backup ? l.exportBackup : l.exportCsv,
      action: () async {
        if (backup) {
          final b = await api.exportWorkspaceBackup(ws.id);
          return Uint8List.fromList(utf8.encode(const JsonEncoder.withIndent('  ').convert(b.toJson())));
        }
        return Uint8List.fromList(utf8.encode(await api.exportTransactionsCsv(ws.id, delimiter: 'semicolon')));
      },
    );
    if (data == null || !mounted) return;
    try {
      final uri = await FilePicker.saveFile(
        fileName: backup ? 'omerta-backup-$stamp.json' : 'omerta-transactions-$stamp.csv',
        bytes: data,
        mimeType: backup ? 'application/json' : 'text/csv',
      );
      if (uri != null && mounted) toast(context, l.exportSaved);
    } catch (e) {
      if (mounted) toast(context, describeError(context, e));
    }
  }

  @override
  Widget build(BuildContext context) {
    final l = context.l10n;
    final merges = ref.watch(mergeSuggestionsProvider);
    Widget tile(IconData icon, String title, String subtitle, VoidCallback onTap) => ListTile(
      minTileHeight: 60,
      leading: Container(
        width: 40,
        height: 40,
        decoration: BoxDecoration(color: context.tokens.brassFill, borderRadius: BorderRadius.circular(12)),
        child: Icon(icon, color: context.colors.primary, size: 20),
      ),
      title: Text(title),
      subtitle: Text(subtitle),
      trailing: const Icon(Icons.chevron_right_rounded),
      onTap: onTap,
    );
    return OmertaPage(
      title: l.importTitle,
      onRefresh: () async => ref.invalidate(mergeSuggestionsProvider),
      slivers: [
        if (_lastResult != null)
          SliverBox(
            GlassCard(
              child: Row(
                children: [
                  Icon(Icons.check_circle_rounded, color: context.tokens.positive),
                  const SizedBox(width: 10),
                  Expanded(child: Text(_lastResult!, style: context.text.bodyMedium)),
                ],
              ),
            ),
          ),
        SliverBox(
          Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              GroupHeader(l.importGroup),
              GlassCard(
                padding: const EdgeInsets.symmetric(horizontal: 4, vertical: 2),
                child: Column(
                  children: [
                    tile(
                      Icons.description_outlined,
                      l.importBankCsv,
                      l.importBankCsvHint,
                      () => _import(ImportKind.bankCsv),
                    ),
                    tile(
                      Icons.grid_on_rounded,
                      l.importFinanzguru,
                      l.importFinanzguruHint,
                      () => _import(ImportKind.finanzguru),
                    ),
                    tile(
                      Icons.show_chart_rounded,
                      l.importPortfolio,
                      l.importPortfolioHint,
                      () => _import(ImportKind.portfolioCsv),
                    ),
                    tile(
                      Icons.settings_backup_restore_rounded,
                      l.importBackup,
                      l.importBackupHint,
                      () => _import(ImportKind.backup),
                    ),
                  ],
                ),
              ),
              GroupHeader(l.exportGroup),
              GlassCard(
                padding: const EdgeInsets.symmetric(horizontal: 4, vertical: 2),
                child: Column(
                  children: [
                    tile(Icons.table_view_outlined, l.exportCsv, l.exportCsvHint, () => _export(backup: false)),
                    tile(Icons.archive_outlined, l.exportBackup, l.exportBackupHint, () => _export(backup: true)),
                  ],
                ),
              ),
              GroupHeader(l.mergeGroup),
            ],
          ),
        ),
        SliverBox(
          AsyncBody<List<AccountMergeSuggestion>>(
            value: merges,
            onRetry: () => ref.invalidate(mergeSuggestionsProvider),
            builder: (list) => list.isEmpty
                ? GlassCard(child: Text(l.mergeNone, style: context.text.bodySmall))
                : Column(
                    children: [
                      for (final s in list)
                        Padding(
                          padding: const EdgeInsets.only(bottom: 10),
                          child: _MergeCard(s: s),
                        ),
                    ],
                  ),
          ),
        ),
      ],
    );
  }
}

class _MergeCard extends ConsumerWidget {
  const _MergeCard({required this.s});
  final AccountMergeSuggestion s;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = context.l10n;
    Widget side(Account a, String provider, int count) => Expanded(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            a.name,
            maxLines: 1,
            overflow: TextOverflow.ellipsis,
            style: context.text.bodyMedium?.copyWith(fontWeight: FontWeight.w600),
          ),
          Text('$provider · ${l.txCount(count)}', style: context.text.bodySmall),
          if (a.ibanMasked != null)
            Text(
              a.ibanMasked!,
              style: dataStyle(context, size: 11, weight: FontWeight.w500, color: context.colors.onSurfaceVariant),
            ),
        ],
      ),
    );
    return GlassCard(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Row(
            children: [
              side(s.sourceAccount, s.sourceProvider, s.sourceTxCount),
              Padding(
                padding: const EdgeInsets.symmetric(horizontal: 8),
                child: Icon(Icons.arrow_forward_rounded, color: context.colors.primary),
              ),
              side(s.targetAccount, s.targetProvider, s.targetTxCount),
            ],
          ),
          const SizedBox(height: 8),
          StatusPill(s.matchReason, tone: Tone.info),
          const SizedBox(height: 10),
          FilledButton(
            onPressed: () async {
              final ws = ref.read(activeWorkspaceProvider)!;
              final api = ref.read(apiProvider)!;
              final body = AccountMergeRequest(
                sourceAccountId: s.sourceAccount.id,
                targetAccountId: s.targetAccount.id,
              );
              final dry = await runAdmin(
                context,
                ref,
                title: l.mergeAction,
                subject: '${s.sourceAccount.name} → ${s.targetAccount.name}',
                action: () => api.mergeAccounts(
                  ws.id,
                  body: AccountMergeRequest(
                    sourceAccountId: body.sourceAccountId,
                    targetAccountId: body.targetAccountId,
                    dryRun: true,
                  ),
                ),
              );
              if (dry == null || !context.mounted) return;
              final ok = await confirmAction(
                context,
                title: l.mergeConfirm,
                message: l.mergeConfirmBody(dry.transactionsMoved, dry.transactionsDeduplicated),
                confirmLabel: l.mergeAction,
                destructive: true,
              );
              if (!ok || !context.mounted) return;
              final r = await runAdmin(
                context,
                ref,
                title: l.mergeAction,
                action: () => api.mergeAccounts(ws.id, body: body),
              );
              if (r != null) {
                refreshWorkspaceData(ref);
                ref.invalidate(mergeSuggestionsProvider);
              }
            },
            child: Text(l.mergeAction),
          ),
        ],
      ),
    );
  }
}

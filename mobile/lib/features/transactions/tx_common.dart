import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../../api/generated/models.dart';
import '../../core/api.dart';
import '../../data/account_view.dart';
import '../../data/providers.dart';
import '../../ui/bits.dart';
import '../../ui/common.dart';

/// Visual tone of a transaction row badge.
Tone txTone(Transaction t) {
  if (t.isInternalTransfer) return Tone.neutral;
  if (t.categoryId == null) return Tone.warning;
  if (t.amountMinor > 0) return Tone.positive;
  return Tone.brass;
}

String txTitle(BuildContext context, Transaction t) {
  final n = (t.merchantName ?? t.counterpartyName ?? '').trim();
  if (n.isNotEmpty) return n;
  final r = (t.remittanceInfo ?? '').trim();
  return r.isNotEmpty ? r : context.l10n.txUnknownCounterparty;
}

String txSubtitle(BuildContext context, Transaction t, Map<String, String> categories, Map<String, Account> accounts) {
  final l = context.l10n;
  final cat = t.isInternalTransfer
      ? l.txTransfer
      : (t.categoryId == null ? l.txUncategorized : (categories[t.categoryId] ?? l.txUncategorized));
  final account = accounts[t.accountId];
  final acc = account == null ? null : accountTitle(account, l.accountType);
  return [
    cat,
    ?acc,
    if (t.status == 'pending') l.txPending,
    if (t.duplicateState == 'suspect') l.txSuspect else if (t.duplicateOf != null) l.txHiddenDuplicate,
  ].join(' · ');
}

/// Records the decision on a possible duplicate ("confirm" or "keep") and refreshes the
/// read models the booking counts in.
Future<Transaction?> decideDuplicate(BuildContext context, WidgetRef ref, Transaction t, String action) async {
  final ws = ref.read(activeWorkspaceProvider);
  final api = ref.read(apiProvider);
  if (ws == null || api == null) return null;
  try {
    final updated = await api.decideTransactionDuplicate(
      ws.id,
      t.id,
      body: TransactionDuplicateRequest(action: action),
    );
    ref.invalidate(transactionsProvider);
    ref.invalidate(accountsProvider);
    ref.invalidate(spendingProvider);
    ref.invalidate(budgetStatusProvider);
    return updated;
  } catch (e) {
    if (context.mounted) toast(context, describeError(context, e));
    return null;
  }
}

final accountsByIdProvider = Provider<Map<String, Account>>((ref) {
  final list = ref.watch(accountsProvider).value ?? const [];
  return {for (final a in list) a.id: a};
});

/// Applies a partial update and refreshes dependent read models.
Future<Transaction?> patchTransaction(
  BuildContext context,
  WidgetRef ref,
  Transaction t,
  TransactionUpdateRequest body,
) async {
  final ws = ref.read(activeWorkspaceProvider);
  final api = ref.read(apiProvider);
  if (ws == null || api == null) return null;
  try {
    final updated = await api.updateTransaction(ws.id, t.id, body: body);
    ref.invalidate(transactionsProvider);
    ref.invalidate(uncategorizedProvider);
    ref.invalidate(spendingProvider);
    ref.invalidate(budgetStatusProvider);
    return updated;
  } catch (e) {
    if (context.mounted) toast(context, describeError(context, e));
    return null;
  }
}

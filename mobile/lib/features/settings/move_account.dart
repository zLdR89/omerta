import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../../api/generated/client.dart';
import '../../api/generated/models.dart';
import '../../l10n/generated/app_localizations.dart';
import '../../ui/admin.dart';
import '../../ui/common.dart';
import '../../ui/sheets.dart';

/// What a move changes, one line per effect; effects that do not occur are left out.
List<String> moveLines(AppLocalizations l, MoveResult r) => [
  l.accountMoveBookings(r.transactions),
  if (r.categorized > 0) l.accountMoveCategorized(r.categorized),
  if (r.categoriesCreated.isNotEmpty) l.accountMoveCreated(r.categoriesCreated.join(', ')),
  if (r.contractsCleared > 0) l.accountMoveContracts(r.contractsCleared),
  if (r.personsCleared > 0 || r.accountPersonsCleared > 0) l.accountMovePersons,
  if (r.transfersReopened > 0) l.accountMoveTransfers(r.transfersReopened),
  if (r.sharesEnded > 0) l.accountMoveShares(r.sharesEnded),
  if (r.linksSplit > 0) l.accountMoveLinks(r.linksSplit),
  if (r.connectionMoved) l.accountMoveConnection,
];

/// Loads what moving the account changes and asks the user; true when it may go ahead.
Future<bool> confirmMove(
  BuildContext context,
  WidgetRef ref,
  OmertaApi api, {
  required String workspaceId,
  required String accountId,
  required Workspace target,
}) async {
  final l = context.l10n;
  final preview = await runAdmin(
    context,
    ref,
    title: l.accountMoveWorkspace,
    subject: target.name,
    action: () => api.previewMoveAccount(workspaceId, accountId, body: MoveTargetRequest(targetWorkspaceId: target.id)),
  );
  if (preview == null || !context.mounted) return false;
  return confirmAction(
    context,
    title: l.accountMoveTitle(target.name),
    message: moveLines(l, preview).join('\n\n'),
    confirmLabel: l.accountMoveConfirm,
  );
}

import '../api/generated/models.dart';

/// What the signed-in user may do in the active workspace (ADR-0012). It only decides
/// what the app offers; the server checks every request itself.
class Access {
  const Access({this.role = 'owner', this.share});

  factory Access.of(Workspace? ws, [SharedEntry? share]) =>
      Access(role: share != null ? 'viewer' : ws?.role ?? 'owner', share: share);

  final String role;

  /// Set while the active entry is a set of accounts someone else shares.
  final SharedEntry? share;

  bool get isShare => share != null;

  /// Owner: connections, imports, portfolio, members, exports, tokens.
  bool get manage => !isShare && role == 'owner';

  /// Owner or editor: the daily work (categories, rules, budgets, contracts, account names).
  bool get edit => manage || (!isShare && role == 'editor');

  /// Nothing can be changed here.
  bool get readOnly => !edit && share?.access != 'edit';

  /// Category, note and transfer flag of a booking on this account.
  bool editBooking(String accountId) => edit || (share?.editAccountIds.contains(accountId) ?? false);
}

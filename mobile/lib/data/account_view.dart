import '../api/generated/models.dart';
import 'providers.dart' show isDormantAccount;

/// Presentation helpers for accounts, shared by the overview, filters and sheets.
/// Mirrors the web client's `lib/accounts.ts` so both read the same.

final _uuid = RegExp(r'^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$', caseSensitive: false);
final _email = RegExp(r'^\S+@\S+\.\S+$');
final _last4 = RegExp(r'[*•]{2,}\s*(\d{4})\s*$');

bool _isTechnicalName(String name) {
  final n = name.trim();
  return n.isEmpty || n.contains('****') || n.contains('••••') || _uuid.hasMatch(n) || _email.hasMatch(n);
}

/// The last four digits of the masked IBAN or card number, or ''.
String accountLast4(Account a) {
  for (final src in [a.ibanMasked ?? '', a.name]) {
    final m = _last4.firstMatch(src.trim());
    if (m != null) return m.group(1)!;
  }
  return '';
}

/// Display name: nickname, else bank plus product (or type; a co-branded card is just its
/// product, a wallet just its provider), else the stored name
/// unless it is technical. The holder's name some banks report is never shown.
String accountTitle(Account a, String Function(String type) typeLabel) {
  final nick = (a.nickname ?? '').trim();
  if (nick.isNotEmpty) return nick;
  final bank = (a.bankName ?? '').trim();
  final product = (a.product ?? '').trim();
  final brand = (a.brand ?? '').trim();
  if (brand.isNotEmpty) return product.isNotEmpty ? product : '$brand ${typeLabel(a.accountType)}'.trim();
  if (bank.isNotEmpty && product.isEmpty && a.accountType == 'wallet') return bank;
  if (bank.isNotEmpty) {
    if (product.isNotEmpty && product.toLowerCase().startsWith(bank.toLowerCase())) return product;
    return '$bank ${product.isNotEmpty ? product : typeLabel(a.accountType)}'.trim();
  }
  if (product.isNotEmpty) return product;
  if (!_isTechnicalName(a.name)) return a.name.trim();
  return typeLabel(a.accountType);
}

/// Second line: type, masked number and a foreign currency ("Girokonto · ••3814").
String accountSubtitle(Account a, String Function(String type) typeLabel, {String homeCurrency = 'EUR'}) {
  final last4 = accountLast4(a);
  final cur = a.currency.toUpperCase();
  return [
    typeLabel(a.accountType),
    if (last4.isNotEmpty) '••$last4',
    if (cur.isNotEmpty && cur != homeCurrency.toUpperCase()) cur,
  ].where((s) => s.isNotEmpty).join(' · ');
}

/// Short bank monogram: "ING", "C24", "DK" for "Deutsche Kreditbank".
String bankMonogram(Account a, String Function(String type) typeLabel) {
  final bank = (a.bankName ?? '').trim();
  final src = bank.isNotEmpty ? bank : accountTitle(a, typeLabel);
  final words = src.split(RegExp(r'\s+')).where((w) => w.isNotEmpty).toList();
  if (words.isEmpty) return '?';
  if (words.first.length <= 4 && RegExp(r'[A-Z0-9]').hasMatch(words.first)) {
    return words.first.toUpperCase();
  }
  if (words.length == 1) return words.first.substring(0, words.first.length < 2 ? 1 : 2).toUpperCase();
  return (words[0][0] + words[1][0]).toUpperCase();
}

/// Stable hue (0-359) per bank, identical to the web client.
int bankHue(String name) {
  var h = 0;
  for (final c in name.toLowerCase().codeUnits) {
    h = (h * 31 + c) % 360;
  }
  return h;
}

/// Bookings of linked sources hidden because another source holds them too.
int hiddenDuplicatesOf(Account a) =>
    (a.linkedSources ?? const <LinkedSource>[]).fold(0, (n, s) => n + s.hiddenDuplicates);

/// Currency pockets (same IBAN, other currency) by the id of their main account; only
/// pockets whose main account is in [accounts] are grouped.
Map<String, List<Account>> pocketsByParent(List<Account> accounts) {
  final ids = {for (final a in accounts) a.id};
  final out = <String, List<Account>>{};
  for (final a in accounts) {
    final p = a.currencyParentId;
    if (p != null && ids.contains(p)) (out[p] ??= []).add(a);
  }
  return out;
}

/// Folded away in overviews: hidden by the user or dormant.
bool isFoldedAccount(Account a, DateTime now) => (a.hidden ?? false) || isDormantAccount(a, now);

enum AccountGrouping { purpose, bank, person, type, none }

/// What an account is for. Mirrors web/src/lib/accounts.ts.
enum AccountPurpose { everyday, savings, invest, other }

const _purposeByType = {
  'checking': AccountPurpose.everyday,
  'current': AccountPurpose.everyday,
  'card': AccountPurpose.everyday,
  'credit_card': AccountPurpose.everyday,
  'wallet': AccountPurpose.everyday,
  'cash': AccountPurpose.everyday,
  'savings': AccountPurpose.savings,
  'deposit': AccountPurpose.savings,
  'fixed_deposit': AccountPurpose.savings,
  'brokerage_cash': AccountPurpose.invest,
  'brokerage': AccountPurpose.invest,
  'investment': AccountPurpose.invest,
};

AccountPurpose typePurpose(String accountType) => _purposeByType[accountType] ?? AccountPurpose.other;

/// Pinned purpose ("@savings") of an account, or null when it is in an own group.
AccountPurpose? accountPurpose(Account a) {
  final g = (a.groupName ?? '').trim();
  if (g.startsWith('@')) {
    final p = AccountPurpose.values.where((v) => v.name == g.substring(1)).firstOrNull;
    if (p != null) return p;
  }
  if (g.isNotEmpty) return null;
  return typePurpose(a.accountType);
}

/// Own group name of an account, or null.
String? accountCustomGroup(Account a) => accountPurpose(a) == null ? a.groupName!.trim() : null;

/// The group_name to store when [a] is put into the group [key]; null when the grouping
/// has no stored group (bank, type).
String? groupNameForKey(Account a, String key, String label) {
  if (key.startsWith('purpose:')) {
    final p = key.substring('purpose:'.length);
    return p == typePurpose(a.accountType).name ? '' : '@$p';
  }
  if (key.startsWith('custom:')) return label;
  return null;
}

/// Own group names in use, in order of first appearance.
List<String> customGroupNames(List<Account> accounts) {
  final out = <String>[];
  for (final a in accounts) {
    final g = accountCustomGroup(a);
    if (g != null && !out.any((x) => x.toLowerCase() == g.toLowerCase())) out.add(g);
  }
  return out;
}

/// Moves [id] in front of [beforeId] and returns the new ID order.
List<String> moveAccountBefore(List<String> ids, String id, String beforeId) {
  if (id == beforeId || !ids.contains(id) || !ids.contains(beforeId)) return ids;
  final out = [...ids]..remove(id);
  out.insert(out.indexOf(beforeId), id);
  return out;
}

class AccountGroup {
  AccountGroup(this.key, this.label);
  final String key;
  final String label;
  final List<Account> accounts = [];
}

/// Groups accounts while keeping their manual order; groups in order of first appearance.
List<AccountGroup> groupAccounts(
  List<Account> accounts,
  AccountGrouping mode, {
  required String Function(String type) typeLabel,
  required String unknownBank,
  required String unassigned,
  required String? Function(String id) personName,
  String Function(AccountPurpose p)? purposeLabel,
}) {
  if (mode == AccountGrouping.none) return [AccountGroup('all', '')..accounts.addAll(accounts)];
  if (mode == AccountGrouping.purpose) {
    final fixed = <AccountPurpose, AccountGroup>{};
    final custom = <String, AccountGroup>{};
    for (final a in accounts) {
      final p = accountPurpose(a);
      if (p == null) {
        final name = accountCustomGroup(a)!;
        custom
            .putIfAbsent('custom:${name.toLowerCase()}', () => AccountGroup('custom:${name.toLowerCase()}', name))
            .accounts
            .add(a);
      } else {
        fixed.putIfAbsent(p, () => AccountGroup('purpose:${p.name}', purposeLabel?.call(p) ?? p.name)).accounts.add(a);
      }
    }
    return [
      ?fixed[AccountPurpose.everyday],
      ?fixed[AccountPurpose.savings],
      ?fixed[AccountPurpose.invest],
      ...custom.values,
      ?fixed[AccountPurpose.other],
    ];
  }
  final groups = <String, AccountGroup>{};
  for (final a in accounts) {
    String key;
    String label;
    switch (mode) {
      case AccountGrouping.bank:
        final bank = (a.bankName ?? '').trim();
        label = bank.isEmpty ? unknownBank : bank;
        key = 'bank:${label.toLowerCase()}';
      case AccountGrouping.person:
        final name = a.personId == null ? null : personName(a.personId!);
        key = 'person:${name == null ? '' : a.personId}';
        label = name ?? unassigned;
      case AccountGrouping.type:
      case AccountGrouping.none:
      case AccountGrouping.purpose:
        key = 'type:${a.accountType}';
        label = typeLabel(a.accountType);
    }
    groups.putIfAbsent(key, () => AccountGroup(key, label)).accounts.add(a);
  }
  return groups.values.toList();
}

/// Moves [id] one step up/down (delta -1/+1) and returns the new ID order.
List<String> moveAccountId(List<String> ids, String id, int delta) {
  final from = ids.indexOf(id);
  if (from < 0) return ids;
  final to = (from + delta).clamp(0, ids.length - 1);
  if (to == from) return ids;
  final out = [...ids]..removeAt(from);
  out.insert(to, id);
  return out;
}

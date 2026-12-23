import 'package:flutter_test/flutter_test.dart';
import 'package:omerta/api/generated/models.dart';
import 'package:omerta/data/account_view.dart';

Account _a({
  String id = 'a',
  String name = 'Giro',
  String type = 'checking',
  String currency = 'EUR',
  int balance = 0,
  String? iban,
  String? bank,
  String? product,
  String? brand,
  String? nickname,
  String? person,
  bool? hidden,
  String? group,
}) => Account(
  id: id,
  workspaceId: 'w',
  connectionId: 'c',
  externalId: 'x',
  name: name,
  ibanMasked: iban,
  accountType: type,
  currency: currency,
  balanceMinor: balance,
  bankName: bank,
  product: product,
  brand: brand,
  nickname: nickname,
  personId: person,
  groupName: group,
  hidden: hidden,
  createdAt: DateTime.utc(2026),
  updatedAt: DateTime.utc(2026),
);

String _type(String t) => const {'checking': 'Girokonto', 'card': 'Kreditkarte'}[t] ?? 'Konto';

void main() {
  test('title prefers nickname, then bank plus product or type', () {
    expect(accountTitle(_a(nickname: 'Haushalt', bank: 'ING'), _type), 'Haushalt');
    expect(accountTitle(_a(name: 'Holder Name', bank: 'ING', product: 'Giro'), _type), 'ING Giro');
    expect(accountTitle(_a(bank: 'C24', product: 'C24 Smartkonto'), _type), 'C24 Smartkonto');
    expect(accountTitle(_a(name: 'Holder Name', bank: 'Revolut'), _type), 'Revolut Girokonto');
  });

  test('co-branded cards are titled by product, wallets by provider', () {
    expect(
      accountTitle(_a(type: 'card', bank: 'Some Bank', product: 'Amazon Visa', brand: 'Amazon'), _type),
      'Amazon Visa',
    );
    expect(accountTitle(_a(type: 'card', bank: 'Some Bank', brand: 'Amazon'), _type), 'Amazon Kreditkarte');
    expect(accountTitle(_a(type: 'wallet', bank: 'PayPal'), _type), 'PayPal');
    expect(typePurpose('wallet'), AccountPurpose.everyday);
  });

  test('technical names are never shown', () {
    expect(accountTitle(_a(name: 'DE26 **** **** **** 3814'), _type), 'Girokonto');
    expect(accountTitle(_a(name: '5837bec3-6171-31aa-a76d-24d03e9f128a'), _type), 'Girokonto');
    expect(accountTitle(_a(name: 'someone@example.org'), _type), 'Girokonto');
    expect(accountTitle(_a(name: 'Urlaubskasse'), _type), 'Urlaubskasse');
  });

  test('subtitle shows type, last digits and a foreign currency', () {
    final a = _a(iban: 'DE26 **** **** **** 3814', currency: 'USD');
    expect(accountLast4(a), '3814');
    expect(accountLast4(_a(name: 'Card **** 0118')), '0118');
    expect(accountLast4(_a(iban: '•••• 4821')), '4821');
    expect(accountSubtitle(a, _type), 'Girokonto · ••3814 · USD');
  });

  test('monograms and hues are stable', () {
    expect(bankMonogram(_a(bank: 'ING'), _type), 'ING');
    expect(bankMonogram(_a(bank: 'Deutsche Kreditbank'), _type), 'DK');
    expect(bankMonogram(_a(bank: 'Revolut'), _type), 'RE');
    expect(bankHue('ING'), bankHue('ing'));
  });

  test('groups keep manual order and first appearance', () {
    final accts = [
      _a(id: '1', bank: 'ING'),
      _a(id: '2', bank: 'C24', person: 'p1'),
      _a(id: '3', bank: 'ing'),
      _a(id: '4'),
    ];
    final byBank = groupAccounts(
      accts,
      AccountGrouping.bank,
      typeLabel: _type,
      unknownBank: 'Sonstige',
      unassigned: 'Nicht zugeordnet',
      personName: (id) => id == 'p1' ? 'Alex' : null,
    );
    expect(byBank.map((g) => '${g.label}:${g.accounts.map((a) => a.id).join(',')}'), [
      'ING:1,3',
      'C24:2',
      'Sonstige:4',
    ]);
    final byPerson = groupAccounts(
      accts,
      AccountGrouping.person,
      typeLabel: _type,
      unknownBank: 'Sonstige',
      unassigned: 'Nicht zugeordnet',
      personName: (id) => id == 'p1' ? 'Alex' : null,
    );
    expect(byPerson.map((g) => g.label), ['Nicht zugeordnet', 'Alex']);
  });

  test('hidden accounts fold and ids move', () {
    expect(isFoldedAccount(_a(balance: 5, hidden: true), DateTime.utc(2026, 12)), isTrue);
    expect(isFoldedAccount(_a(balance: 5), DateTime.utc(2026, 12)), isFalse);
    expect(moveAccountId(['a', 'b', 'c'], 'c', -1), ['a', 'c', 'b']);
    expect(moveAccountId(['a', 'b', 'c'], 'a', -1), ['a', 'b', 'c']);
  });

  group('purpose groups', () {
    test('everyday, savings, investing, own groups, other', () {
      final list = [
        _a(id: 'x', type: 'loan'),
        _a(id: 's', type: 'savings'),
        _a(id: 'h', group: 'Urlaub'),
        _a(id: 'g'),
        _a(id: 'p', group: '@savings'),
        _a(id: 'b', type: 'brokerage_cash'),
      ];
      final groups = groupAccounts(
        list,
        AccountGrouping.purpose,
        typeLabel: (t) => t,
        unknownBank: '?',
        unassigned: '-',
        personName: (_) => null,
      );
      expect(groups.map((g) => g.key), [
        'purpose:everyday',
        'purpose:savings',
        'purpose:invest',
        'custom:urlaub',
        'purpose:other',
      ]);
      expect(groups[1].accounts.map((a) => a.id), ['s', 'p']);
      expect(customGroupNames(list), ['Urlaub']);
    });

    test('drop targets store the smallest group name', () {
      final giro = _a();
      expect(groupNameForKey(giro, 'purpose:everyday', 'Alltag'), '');
      expect(groupNameForKey(giro, 'purpose:savings', 'Sparen'), '@savings');
      expect(groupNameForKey(giro, 'custom:urlaub', 'Urlaub'), 'Urlaub');
      expect(groupNameForKey(giro, 'bank:ing', 'ING'), isNull);
      expect(moveAccountBefore(['a', 'b', 'c'], 'c', 'a'), ['c', 'a', 'b']);
    });
  });

  test('currency pockets group under their main account; linked sources count hidden duplicates', () {
    Account withJson(Account a, Map<String, Object?> extra) => Account.fromJson({...a.toJson(), ...extra});
    final eur = _a(id: 'eur', balance: 5000);
    final usd = withJson(_a(id: 'usd', currency: 'USD', balance: 1200), {'currency_parent_id': 'eur'});
    final gbp = withJson(_a(id: 'gbp', currency: 'GBP'), {'currency_parent_id': 'eur'});
    final orphan = withJson(_a(id: 'chf', currency: 'CHF'), {'currency_parent_id': 'gone'});
    final groups = pocketsByParent([eur, usd, gbp, orphan]);
    expect(groups.keys, ['eur']);
    expect(groups['eur']!.map((a) => a.id), ['usd', 'gbp']);
    final giro = withJson(eur, {
      'linked_sources': [
        {
          'account_id': 'imp',
          'name': 'Import',
          'provider': 'manual_import',
          'transaction_count': 45,
          'hidden_duplicates': 5,
        },
        {
          'account_id': 'old',
          'name': 'Old',
          'provider': 'enable_banking',
          'transaction_count': 3,
          'hidden_duplicates': 2,
        },
      ],
    });
    expect(hiddenDuplicatesOf(giro), 7);
    expect(hiddenDuplicatesOf(eur), 0);
  });
}

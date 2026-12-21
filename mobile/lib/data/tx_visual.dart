import '../api/generated/models.dart';

/// Icon keys and booking kinds, mirroring the web client's `lib/txVisual.ts`.

const _known = {
  'banknote',
  'home',
  'zap',
  'shopping-cart',
  'utensils',
  'car',
  'repeat',
  'shield',
  'wifi',
  'heart',
  'bag',
  'landmark',
  'arrow-left-right',
};

final _nameHints = <(RegExp, String)>[
  (RegExp(r'gehalt|lohn|einnahm|income|salary', caseSensitive: false), 'banknote'),
  (RegExp(r'miete|wohn|housing|rent|haus', caseSensitive: false), 'home'),
  (RegExp(r'strom|energie|gas|wasser|nebenkost|utilit', caseSensitive: false), 'zap'),
  (RegExp(r'lebensmittel|supermarkt|grocer|drogerie', caseSensitive: false), 'shopping-cart'),
  (RegExp(r'restaurant|gastro|essen|dining|café|cafe|lieferdienst', caseSensitive: false), 'utensils'),
  (RegExp(r'mobilit|auto|tank|transport|bahn|öpnv|reise|travel', caseSensitive: false), 'car'),
  (RegExp(r'abo|subscription|streaming|vertr', caseSensitive: false), 'repeat'),
  (RegExp(r'versicher|insurance', caseSensitive: false), 'shield'),
  (RegExp(r'internet|mobilfunk|telefon|telecom', caseSensitive: false), 'wifi'),
  (RegExp(r'gesundheit|apotheke|arzt|health|sport|fitness', caseSensitive: false), 'heart'),
  (RegExp(r'shopping|einkauf|kleidung|elektronik', caseSensitive: false), 'bag'),
  (RegExp(r'steuer|gebühr|tax|fee|bank', caseSensitive: false), 'landmark'),
  (RegExp(r'umbuchung|transfer|spar', caseSensitive: false), 'arrow-left-right'),
];

/// Icon for a category: its stored icon, else a guess from its name.
String? categoryIconKey(Category? c) {
  if (c == null) return null;
  if (c.icon != null && _known.contains(c.icon)) return c.icon;
  for (final (re, key) in _nameHints) {
    if (re.hasMatch(c.name)) return key;
  }
  return null;
}

enum BookingKind { transfer, income, card, debit, transferOut, payment }

final _card = RegExp(
  r'kartenzahlung|karte\b|card|\bpos\b|visa|mastercard|girocard|debitk|apple pay|google pay',
  caseSensitive: false,
);
final _debit = RegExp(r'lastschrift|direct debit|\bsdd\b|mandat|einzug', caseSensitive: false);
final _transfer = RegExp(
  r'überweisung|ueberweisung|dauerauftrag|transfer|standing order|gutschrift',
  caseSensitive: false,
);

/// What kind of booking it is, from the flags and the bank's booking text.
BookingKind txKind(Transaction t) {
  if (t.isInternalTransfer) return BookingKind.transfer;
  if (t.amountMinor > 0) return BookingKind.income;
  final text = '${t.remittanceInfo ?? ''} ${t.counterpartyName ?? ''}';
  if (_card.hasMatch(text)) return BookingKind.card;
  if (_debit.hasMatch(text)) return BookingKind.debit;
  if (_transfer.hasMatch(text)) return BookingKind.transferOut;
  return BookingKind.payment;
}

const _kindIcon = {
  BookingKind.transfer: 'arrow-left-right',
  BookingKind.income: 'arrow-down-left',
  BookingKind.card: 'credit-card',
  BookingKind.debit: 'file-text',
  BookingKind.transferOut: 'send',
  BookingKind.payment: 'circle',
};

/// Icon key, optional category colour (#rrggbb) and kind for a booking.
({String icon, String? color, BookingKind kind}) txVisual(Transaction t, Category? category) {
  final kind = txKind(t);
  final fromCat = t.isInternalTransfer ? null : categoryIconKey(category);
  final c = category?.color;
  final color = fromCat != null && c != null && RegExp(r'^#[0-9a-fA-F]{6}$').hasMatch(c) ? c : null;
  return (icon: fromCat ?? _kindIcon[kind]!, color: color, kind: kind);
}

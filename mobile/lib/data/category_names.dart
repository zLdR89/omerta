import 'dart:ui' show PlatformDispatcher;

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../api/generated/models.dart';
import '../core/preferences.dart';

/// German names of the server's built-in categories (same table as the web client).
const _systemDe = {
  'income': 'Einnahmen',
  'housing': 'Wohnen',
  'utilities': 'Nebenkosten & Energie',
  'groceries': 'Lebensmittel',
  'dining': 'Gastronomie',
  'transport': 'Mobilität',
  'subscriptions': 'Abos & Verträge',
  'insurance': 'Versicherungen',
  'telecom': 'Internet & Mobilfunk',
  'health': 'Gesundheit',
  'shopping': 'Einkaufen',
  'taxes & fees': 'Steuern & Gebühren',
  'transfer': 'Umbuchung',
  'uncategorized': 'Unkategorisiert',
};

/// Display name of a category in [languageCode]; user categories keep their own name.
String categoryName(Category c, String languageCode) {
  if (!c.isSystem || languageCode != 'de') return c.name;
  return _systemDe[c.name.trim().toLowerCase()] ?? c.name;
}

/// Display name using the language of [context].
String categoryLabel(BuildContext context, Category c) => categoryName(c, Localizations.localeOf(context).languageCode);

/// The app's effective language: the chosen one, else the device language.
final appLanguageProvider = Provider<String>((ref) {
  final code = ref.watch(preferencesProvider).localeCode;
  return code ?? PlatformDispatcher.instance.locale.languageCode;
});

/// Translates a category name the server sends as text (budgets, summaries). Only the
/// built-in English names are translated; anything else is shown as is.
String categoryText(BuildContext context, String name) {
  if (Localizations.localeOf(context).languageCode != 'de') return name;
  return _systemDe[name.trim().toLowerCase()] ?? name;
}

/// Same as [categoryText] for code without a context (language code like `de` or `de_DE`).
String categoryTextIn(String languageCode, String name) {
  if (!languageCode.startsWith('de')) return name;
  return _systemDe[name.trim().toLowerCase()] ?? name;
}

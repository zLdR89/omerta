import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';
import 'package:shared_preferences/shared_preferences.dart';

/// Non-secret UI preferences (theme, language, lock timing, active workspace).
class AppPreferences {
  const AppPreferences({
    this.themeMode = ThemeMode.dark,
    this.localeCode,
    this.lockAfter = const Duration(minutes: 1),
    this.workspaceId,
    this.hapticsEnabled = true,
  });

  final ThemeMode themeMode;

  /// `de`, `en` or null for the system language.
  final String? localeCode;
  final Duration lockAfter;
  final String? workspaceId;
  final bool hapticsEnabled;

  AppPreferences copyWith({
    ThemeMode? themeMode,
    String? Function()? localeCode,
    Duration? lockAfter,
    String? Function()? workspaceId,
    bool? hapticsEnabled,
  }) => AppPreferences(
    themeMode: themeMode ?? this.themeMode,
    localeCode: localeCode != null ? localeCode() : this.localeCode,
    lockAfter: lockAfter ?? this.lockAfter,
    workspaceId: workspaceId != null ? workspaceId() : this.workspaceId,
    hapticsEnabled: hapticsEnabled ?? this.hapticsEnabled,
  );

  static AppPreferences fromStore(SharedPreferences p) => AppPreferences(
    themeMode: ThemeMode.values.firstWhere((m) => m.name == p.getString('theme_mode'), orElse: () => ThemeMode.dark),
    localeCode: p.getString('locale'),
    lockAfter: Duration(seconds: p.getInt('lock_after_s') ?? 60),
    workspaceId: p.getString('workspace_id'),
    hapticsEnabled: p.getBool('haptics') ?? true,
  );

  Future<void> writeTo(SharedPreferences p) async {
    await p.setString('theme_mode', themeMode.name);
    localeCode == null ? await p.remove('locale') : await p.setString('locale', localeCode!);
    await p.remove('lock_enabled'); // the app lock is mandatory (ADR-0009 amendment)
    await p.setInt('lock_after_s', lockAfter.inSeconds);
    workspaceId == null ? await p.remove('workspace_id') : await p.setString('workspace_id', workspaceId!);
    await p.setBool('haptics', hapticsEnabled);
  }
}

final sharedPreferencesProvider = Provider<SharedPreferences>(
  (ref) => throw StateError('sharedPreferencesProvider must be overridden in main()'),
);

final preferencesProvider = NotifierProvider<PreferencesController, AppPreferences>(PreferencesController.new);

class PreferencesController extends Notifier<AppPreferences> {
  @override
  AppPreferences build() => AppPreferences.fromStore(ref.read(sharedPreferencesProvider));

  Future<void> update(AppPreferences Function(AppPreferences) change) async {
    state = change(state);
    await state.writeTo(ref.read(sharedPreferencesProvider));
  }
}

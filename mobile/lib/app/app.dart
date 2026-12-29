import 'package:cupertino_ui/cupertino_ui.dart' show GlobalCupertinoLocalizations;
import 'package:flutter_localizations/flutter_localizations.dart' show GlobalWidgetsLocalizations;
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../core/app_lock.dart';
import '../core/embed_demo.dart';
import '../core/preferences.dart';
import '../features/lock/lock_screen.dart';
import '../l10n/generated/app_localizations.dart';
import '../theme/omerta_theme.dart';
import '../ui/adaptive.dart';
import 'router.dart';

class OmertaApp extends ConsumerStatefulWidget {
  const OmertaApp({super.key});

  @override
  ConsumerState<OmertaApp> createState() => _OmertaAppState();
}

class _OmertaAppState extends ConsumerState<OmertaApp> with WidgetsBindingObserver {
  VoidCallback? _disposeHostBridge;

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addObserver(this);
    if (EmbedDemoConfig.active.embed) {
      _disposeHostBridge = EmbedDemoConfig.listenHostUpdates(
        onTheme: (mode) => ref.read(preferencesProvider.notifier).update((p) => p.copyWith(themeMode: mode)),
        onLocale: (lang) => ref.read(preferencesProvider.notifier).update((p) => p.copyWith(localeCode: () => lang)),
      );
    }
  }

  @override
  void dispose() {
    _disposeHostBridge?.call();
    WidgetsBinding.instance.removeObserver(this);
    super.dispose();
  }

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    final lock = ref.read(appLockProvider.notifier);
    switch (state) {
      case AppLifecycleState.inactive:
        lock.onBackground(left: false);
      case AppLifecycleState.hidden:
      case AppLifecycleState.paused:
        lock.onBackground();
      case AppLifecycleState.resumed:
        lock.onForeground();
      case AppLifecycleState.detached:
        break;
    }
  }

  @override
  Widget build(BuildContext context) {
    final prefs = ref.watch(preferencesProvider);
    final router = ref.watch(routerProvider);
    Haptics.enabled = prefs.hapticsEnabled;
    return MaterialApp.router(
      title: 'Omerta',
      debugShowCheckedModeBanner: false,
      theme: OmertaTheme.light(),
      darkTheme: OmertaTheme.dark(),
      themeMode: prefs.themeMode,
      locale: prefs.localeCode == null ? null : Locale(prefs.localeCode!),
      supportedLocales: AppLocalizations.supportedLocales,
      localizationsDelegates: const [
        AppLocalizations.delegate,
        GlobalMaterialLocalizations.delegate,
        GlobalWidgetsLocalizations.delegate,
        GlobalCupertinoLocalizations.delegate,
      ],
      routerConfig: router,
      builder: (context, child) => LockGate(child: child ?? const SizedBox.shrink()),
    );
  }
}

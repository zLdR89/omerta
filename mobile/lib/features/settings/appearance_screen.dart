import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../../core/preferences.dart';
import '../../ui/adaptive.dart';
import '../../ui/common.dart';
import '../../ui/glass.dart';
import '../../ui/page.dart';

class AppearanceScreen extends ConsumerWidget {
  const AppearanceScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = context.l10n;
    final p = ref.watch(preferencesProvider);
    final ctl = ref.read(preferencesProvider.notifier);
    return OmertaPage(
      title: l.appearanceTitle,
      slivers: [
        SliverBox(
          Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              GroupHeader(l.theme),
              SegmentedButton<ThemeMode>(
                showSelectedIcon: false,
                segments: [for (final m in ThemeMode.values) ButtonSegment(value: m, label: Text(l.themeName(m.name)))],
                selected: {p.themeMode},
                onSelectionChanged: (s) {
                  Haptics.selection();
                  ctl.update((x) => x.copyWith(themeMode: s.first));
                },
              ),
              GroupHeader(l.language),
              SegmentedButton<String>(
                showSelectedIcon: false,
                segments: [
                  for (final c in const ['system', 'de', 'en']) ButtonSegment(value: c, label: Text(l.languageName(c))),
                ],
                selected: {p.localeCode ?? 'system'},
                onSelectionChanged: (s) {
                  Haptics.selection();
                  ctl.update((x) => x.copyWith(localeCode: () => s.first == 'system' ? null : s.first));
                },
              ),
              GroupHeader(l.feedback),
              GlassCard(
                padding: const EdgeInsets.symmetric(horizontal: 4),
                child: SwitchListTile.adaptive(
                  title: Text(l.haptics),
                  subtitle: Text(l.hapticsHint),
                  value: p.hapticsEnabled,
                  onChanged: (v) => ctl.update((x) => x.copyWith(hapticsEnabled: v)),
                ),
              ),
            ],
          ),
        ),
      ],
    );
  }
}

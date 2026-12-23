import 'dart:ui';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../core/tx_seen.dart';
import '../data/views.dart';
import '../theme/brand_tokens.dart';
import '../theme/omerta_theme.dart';
import '../ui/adaptive.dart';
import '../ui/common.dart';

class Destination {
  const Destination(this.icon, this.selectedIcon, this.label, {this.dot = false});
  final IconData icon;
  final IconData selectedIcon;
  final String label;
  final bool dot;
}

List<Destination> destinations(BuildContext context, {bool unreadTransactions = false}) {
  final l = context.l10n;
  return [
    Destination(Icons.space_dashboard_outlined, Icons.space_dashboard_rounded, l.navDashboard),
    Destination(Icons.swap_horiz_rounded, Icons.swap_horiz_rounded, l.navTransactions, dot: unreadTransactions),
    Destination(Icons.description_outlined, Icons.description_rounded, l.navContracts),
    Destination(Icons.bar_chart_rounded, Icons.bar_chart_rounded, l.navAnalytics),
    Destination(Icons.more_horiz_rounded, Icons.more_horiz_rounded, l.navMore),
  ];
}

/// iPad: sidebar instead of the top tab bar (user toggle).
final ipadSidebarProvider = NotifierProvider<_Toggle, bool>(_Toggle.new);

class _Toggle extends Notifier<bool> {
  @override
  bool build() => false;
  void toggle() => state = !state;
}

/// Platform-adaptive navigation around the five destinations:
/// iPhone floating glass tab bar, Android M3 navigation bar,
/// iPad floating top tab bar convertible to a sidebar, Android tablet navigation rail.
class AppShell extends ConsumerWidget {
  const AppShell({super.key, required this.shell});
  final StatefulNavigationShell shell;

  void _go(int i) {
    Haptics.selection();
    shell.goBranch(i, initialLocation: i == shell.currentIndex);
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final compact = context.isCompact;
    final apple = context.isApple;
    // Unread bookings belong to the workspace, not to a combined view.
    final hasUnread = ref.watch(activeViewProvider) == null && ref.watch(unreadTxCountProvider) > 0;
    final dests = destinations(context, unreadTransactions: hasUnread);
    if (compact && apple) {
      final mq = MediaQuery.of(context);
      const barSpace = 62.0 + 24 + 12;
      return Scaffold(
        extendBody: true,
        body: Stack(
          children: [
            MediaQuery(
              data: mq.copyWith(padding: mq.padding.copyWith(bottom: mq.padding.bottom + barSpace)),
              child: shell,
            ),
            Positioned(
              left: 14,
              right: 14,
              bottom: mq.padding.bottom > 0 ? mq.padding.bottom : 16,
              child: _GlassTabBar(destinations: dests, index: shell.currentIndex, onSelect: _go),
            ),
          ],
        ),
      );
    }
    if (compact) {
      return Scaffold(
        body: shell,
        bottomNavigationBar: NavigationBar(
          selectedIndex: shell.currentIndex,
          onDestinationSelected: _go,
          labelBehavior: NavigationDestinationLabelBehavior.alwaysShow,
          destinations: [
            for (final d in dests)
              NavigationDestination(
                icon: _BadgedNavIcon(icon: d.icon, dot: d.dot),
                selectedIcon: _BadgedNavIcon(icon: d.selectedIcon, dot: d.dot),
                label: d.label,
              ),
          ],
        ),
      );
    }
    if (apple) {
      final sidebar = ref.watch(ipadSidebarProvider);
      return Scaffold(
        body: SafeArea(
          bottom: false,
          child: Column(
            children: [
              Padding(
                padding: const EdgeInsets.fromLTRB(16, 8, 16, 8),
                child: Row(
                  children: [
                    _RoundGlassButton(
                      icon: Icons.view_sidebar_outlined,
                      label: sidebar ? context.l10n.navHideSidebar : context.l10n.navShowSidebar,
                      onTap: () => ref.read(ipadSidebarProvider.notifier).toggle(),
                    ),
                    const Spacer(),
                    if (!sidebar)
                      ConstrainedBox(
                        constraints: const BoxConstraints(maxWidth: 560),
                        child: _GlassTabBar(
                          destinations: dests,
                          index: shell.currentIndex,
                          onSelect: _go,
                          height: 52,
                          horizontal: true,
                        ),
                      ),
                    const Spacer(),
                    const SizedBox(width: 44),
                  ],
                ),
              ),
              Expanded(
                child: Row(
                  children: [
                    if (sidebar) _Sidebar(destinations: dests, index: shell.currentIndex, onSelect: _go),
                    Expanded(child: shell),
                  ],
                ),
              ),
            ],
          ),
        ),
      );
    }
    final expanded = context.windowSize == WindowSize.expanded;
    return Scaffold(
      body: Row(
        children: [
          _AndroidRail(
            destinations: dests,
            index: shell.currentIndex,
            onSelect: _go,
            initiallyExtended: false,
            allowExtend: expanded,
          ),
          VerticalDivider(width: 1, color: context.tokens.hairline),
          Expanded(child: shell),
        ],
      ),
    );
  }
}

class _BadgedNavIcon extends StatelessWidget {
  const _BadgedNavIcon({required this.icon, this.dot = false, this.size, this.color});
  final IconData icon;
  final bool dot;
  final double? size;
  final Color? color;

  @override
  Widget build(BuildContext context) {
    final child = Icon(icon, size: size, color: color);
    if (!dot) return child;
    return Stack(
      clipBehavior: Clip.none,
      children: [
        child,
        Positioned(
          top: -2,
          right: -4,
          child: Container(
            width: 7,
            height: 7,
            decoration: BoxDecoration(shape: BoxShape.circle, color: context.colors.primary),
          ),
        ),
      ],
    );
  }
}

class _GlassTabBar extends StatelessWidget {
  const _GlassTabBar({
    required this.destinations,
    required this.index,
    required this.onSelect,
    this.height = 62,
    this.horizontal = false,
  });

  final List<Destination> destinations;
  final int index;
  final ValueChanged<int> onSelect;
  final double height;
  final bool horizontal;

  @override
  Widget build(BuildContext context) {
    final t = context.tokens;
    return DecoratedBox(
      decoration: BoxDecoration(borderRadius: BrandRadii.fullBorder, boxShadow: t.shadow),
      child: ClipRRect(
        borderRadius: BrandRadii.fullBorder,
        child: BackdropFilter(
          filter: ImageFilter.blur(sigmaX: 24, sigmaY: 24),
          child: DecoratedBox(
            decoration: BoxDecoration(
              color: t.glassStrong,
              borderRadius: BrandRadii.fullBorder,
              border: Border.all(color: t.hairlineStrong),
            ),
            child: SizedBox(
              height: height,
              child: Padding(
                padding: const EdgeInsets.all(5),
                child: Semantics(
                  container: true,
                  label: context.l10n.navMain,
                  child: Row(
                    children: [
                      for (var i = 0; i < destinations.length; i++)
                        Expanded(
                          child: _TabItem(
                            destination: destinations[i],
                            selected: i == index,
                            horizontal: horizontal,
                            onTap: () => onSelect(i),
                          ),
                        ),
                    ],
                  ),
                ),
              ),
            ),
          ),
        ),
      ),
    );
  }
}

class _TabItem extends StatelessWidget {
  const _TabItem({required this.destination, required this.selected, required this.onTap, this.horizontal = false});
  final Destination destination;
  final bool selected;
  final VoidCallback onTap;
  final bool horizontal;

  @override
  Widget build(BuildContext context) {
    final cs = context.colors;
    final color = selected ? cs.primary : cs.onSurfaceVariant;
    final icon = _BadgedNavIcon(
      icon: selected ? destination.selectedIcon : destination.icon,
      dot: destination.dot,
      size: 20,
      color: color,
    );
    final label = Text(
      destination.label,
      maxLines: 1,
      overflow: TextOverflow.fade,
      softWrap: false,
      style: TextStyle(fontSize: horizontal ? 13 : 10, fontWeight: FontWeight.w600, color: color),
    );
    return Semantics(
      selected: selected,
      button: true,
      label: destination.label,
      excludeSemantics: true,
      child: InkWell(
        borderRadius: BrandRadii.fullBorder,
        onTap: onTap,
        child: AnimatedContainer(
          duration: context.reduceMotion ? Duration.zero : BrandMotion.fast,
          curve: BrandMotion.standard,
          decoration: BoxDecoration(
            color: selected ? context.tokens.brassFill : Colors.transparent,
            borderRadius: BrandRadii.fullBorder,
          ),
          constraints: const BoxConstraints(minHeight: 44),
          child: horizontal
              ? Row(
                  mainAxisAlignment: MainAxisAlignment.center,
                  children: [
                    icon,
                    const SizedBox(width: 6),
                    Flexible(child: label),
                  ],
                )
              : Column(mainAxisAlignment: MainAxisAlignment.center, children: [icon, const SizedBox(height: 2), label]),
        ),
      ),
    );
  }
}

class _RoundGlassButton extends StatelessWidget {
  const _RoundGlassButton({required this.icon, required this.label, required this.onTap});
  final IconData icon;
  final String label;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final t = context.tokens;
    return Container(
      width: 44,
      height: 44,
      decoration: BoxDecoration(
        color: t.glass,
        borderRadius: BorderRadius.circular(12),
        border: Border.all(color: t.hairline),
      ),
      child: IconButton(tooltip: label, onPressed: onTap, icon: Icon(icon, size: 20)),
    );
  }
}

class _Sidebar extends StatelessWidget {
  const _Sidebar({required this.destinations, required this.index, required this.onSelect});
  final List<Destination> destinations;
  final int index;
  final ValueChanged<int> onSelect;

  @override
  Widget build(BuildContext context) {
    final cs = context.colors;
    return Container(
      width: BrandSpacing.sidebarWidth,
      padding: const EdgeInsets.fromLTRB(12, 4, 12, 12),
      decoration: BoxDecoration(
        border: Border(right: BorderSide(color: context.tokens.hairline)),
      ),
      child: Semantics(
        container: true,
        label: context.l10n.navMain,
        child: ListView(
          children: [
            for (var i = 0; i < destinations.length; i++)
              Padding(
                padding: const EdgeInsets.only(bottom: 4),
                child: ListTile(
                  selected: i == index,
                  selectedTileColor: context.tokens.brassFill,
                  selectedColor: cs.primary,
                  shape: RoundedRectangleBorder(borderRadius: BrandRadii.mdBorder),
                  leading: _BadgedNavIcon(
                    icon: i == index ? destinations[i].selectedIcon : destinations[i].icon,
                    dot: destinations[i].dot,
                  ),
                  title: Text(
                    destinations[i].label,
                    style: TextStyle(fontWeight: i == index ? FontWeight.w700 : FontWeight.w500),
                  ),
                  onTap: () => onSelect(i),
                ),
              ),
          ],
        ),
      ),
    );
  }
}

class _AndroidRail extends StatefulWidget {
  const _AndroidRail({
    required this.destinations,
    required this.index,
    required this.onSelect,
    required this.initiallyExtended,
    required this.allowExtend,
  });

  final List<Destination> destinations;
  final int index;
  final ValueChanged<int> onSelect;
  final bool initiallyExtended;
  final bool allowExtend;

  @override
  State<_AndroidRail> createState() => _AndroidRailState();
}

class _AndroidRailState extends State<_AndroidRail> {
  late bool extended = widget.initiallyExtended;

  @override
  Widget build(BuildContext context) {
    final ext = extended && widget.allowExtend;
    return SafeArea(
      right: false,
      child: NavigationRail(
        extended: ext,
        minWidth: 96,
        minExtendedWidth: 220,
        selectedIndex: widget.index,
        onDestinationSelected: widget.onSelect,
        labelType: ext ? NavigationRailLabelType.none : NavigationRailLabelType.all,
        groupAlignment: -1,
        leading: Column(
          children: [
            const SizedBox(height: 8),
            if (widget.allowExtend)
              IconButton(
                tooltip: context.l10n.navMenu,
                onPressed: () => setState(() => extended = !extended),
                icon: Icon(ext ? Icons.menu_open_rounded : Icons.menu_rounded),
              ),
            const SizedBox(height: 12),
          ],
        ),
        destinations: [
          for (final d in widget.destinations)
            NavigationRailDestination(
              icon: _BadgedNavIcon(icon: d.icon, dot: d.dot),
              selectedIcon: _BadgedNavIcon(icon: d.selectedIcon, dot: d.dot),
              label: Text(d.label),
            ),
        ],
      ),
    );
  }
}

import 'package:material_ui/material_ui.dart';

import '../theme/omerta_theme.dart';
import 'adaptive.dart';
import 'glass.dart';
import 'top_bar.dart';

/// Standard scrolling page: collapsing large title (iOS) / medium top app bar
/// (Android), or an optional global [topBar] with compact page title row,
/// pull-to-refresh, safe padding above floating navigation.
class OmertaPage extends StatelessWidget {
  const OmertaPage({
    super.key,
    required this.title,
    required this.slivers,
    this.actions = const [],
    this.onRefresh,
    this.header,
    this.topBar,
    this.showTitle = true,
    this.largeTitle = true,
    this.showBack,
    this.glow = false,
    this.maxContentWidth = 860,
    this.pinnedActions,
  });

  final String title;
  final List<Widget> slivers;
  final List<Widget> actions;
  final Future<void> Function()? onRefresh;

  /// Replaces the app bar entirely (legacy override).
  final Widget? header;

  /// Global top bar shown above an optional compact page title row.
  final Widget? topBar;

  /// Whether to render the page title row below [topBar].
  final bool showTitle;
  final bool largeTitle;
  final bool? showBack;
  final bool glow;
  final double maxContentWidth;

  /// Actions of the slim bar that stays once the [topBar] has scrolled away; null shows sync and the bell.
  final List<Widget>? pinnedActions;

  @override
  Widget build(BuildContext context) {
    final bottom = MediaQuery.paddingOf(context).bottom;
    final headerSlivers = <Widget>[
      if (topBar != null) ...[
        SliverToBoxAdapter(child: SafeArea(bottom: false, child: topBar!)),
        if (showTitle)
          SliverToBoxAdapter(
            child: Padding(
              padding: const EdgeInsets.fromLTRB(20, 6, 12, 8),
              child: Row(
                crossAxisAlignment: CrossAxisAlignment.center,
                children: [
                  Expanded(
                    child: Semantics(header: true, child: Text(title, style: context.text.headlineMedium)),
                  ),
                  ...actions,
                ],
              ),
            ),
          ),
      ] else if (header != null)
        SliverToBoxAdapter(child: SafeArea(bottom: false, child: header!))
      else if (largeTitle && context.isApple)
        SliverAppBar.large(
          title: Text(title),
          actions: actions,
          automaticallyImplyLeading: showBack ?? true,
          backgroundColor: context.theme.scaffoldBackgroundColor,
        )
      else
        SliverAppBar.medium(
          title: Text(title),
          actions: actions,
          automaticallyImplyLeading: showBack ?? true,
          backgroundColor: context.theme.scaffoldBackgroundColor,
        ),
    ];
    Widget scroll = CustomScrollView(
      physics: const AlwaysScrollableScrollPhysics(parent: BouncingScrollPhysics()),
      slivers: [
        ...headerSlivers,
        for (final s in slivers)
          SliverPadding(
            padding: const EdgeInsets.symmetric(horizontal: 16),
            sliver: SliverConstrainedCrossAxis(maxExtent: maxContentWidth, sliver: s),
          ),
        SliverToBoxAdapter(child: SizedBox(height: bottom + 24)),
      ],
    );
    if (onRefresh != null) {
      scroll = RefreshIndicator.adaptive(
        onRefresh: onRefresh!,
        color: context.colors.primary,
        edgeOffset: (header == null && topBar == null) ? 100 : 0,
        child: scroll,
      );
    }
    if (topBar != null) {
      scroll = _PinnedBar(title: title, actions: pinnedActions, threshold: showTitle ? 100 : 56, child: scroll);
    }
    return Scaffold(
      body: Stack(
        children: [
          if (glow) const Positioned.fill(child: CanvasGlow()),
          Positioned.fill(
            child: MediaQuery.removePadding(context: context, removeBottom: true, child: scroll),
          ),
        ],
      ),
    );
  }
}

/// Shows [CompactTopBar] over [child] once its list has scrolled past [threshold].
class _PinnedBar extends StatefulWidget {
  const _PinnedBar({required this.title, required this.actions, required this.threshold, required this.child});
  final String title;
  final List<Widget>? actions;
  final double threshold;
  final Widget child;

  @override
  State<_PinnedBar> createState() => _PinnedBarState();
}

class _PinnedBarState extends State<_PinnedBar> {
  bool _shown = false;

  bool _onScroll(ScrollNotification n) {
    if (n.depth == 0 && n.metrics.axis == Axis.vertical) {
      final shown = n.metrics.pixels > widget.threshold;
      if (shown != _shown) setState(() => _shown = shown);
    }
    return false;
  }

  @override
  Widget build(BuildContext context) {
    return NotificationListener<ScrollNotification>(
      onNotification: _onScroll,
      child: Stack(
        children: [
          Positioned.fill(child: widget.child),
          Positioned(
            top: 0,
            left: 0,
            right: 0,
            child: AnimatedSwitcher(
              duration: const Duration(milliseconds: 160),
              child: _shown
                  ? CompactTopBar(title: widget.title, actions: widget.actions)
                  : const SizedBox(width: double.infinity),
            ),
          ),
        ],
      ),
    );
  }
}

/// Gap between page sections.
class SliverGap extends StatelessWidget {
  const SliverGap(this.height, {super.key});
  final double height;
  @override
  Widget build(BuildContext context) => SliverToBoxAdapter(child: SizedBox(height: height));
}

/// Wraps a box widget as a sliver with bottom spacing.
class SliverBox extends StatelessWidget {
  const SliverBox(this.child, {super.key, this.gap = 14});
  final Widget child;
  final double gap;
  @override
  Widget build(BuildContext context) => SliverToBoxAdapter(
    child: Padding(
      padding: EdgeInsets.only(bottom: gap),
      child: child,
    ),
  );
}

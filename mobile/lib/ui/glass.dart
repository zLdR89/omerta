import 'dart:ui';

import 'package:material_ui/material_ui.dart';

import '../theme/brand_tokens.dart';
import '../theme/omerta_theme.dart';

/// Brandkit GlassPanel: frosted translucent card with hairline ring in dark
/// mode, solid card with soft elevation in light mode.
class GlassCard extends StatelessWidget {
  const GlassCard({
    super.key,
    required this.child,
    this.padding = const EdgeInsets.all(14),
    this.radius = BrandRadii.lg,
    this.onTap,
    this.blur = false,
    this.color,
    this.semanticLabel,
  });

  final Widget child;
  final EdgeInsetsGeometry padding;
  final double radius;
  final VoidCallback? onTap;

  /// Real backdrop blur; only for surfaces floating over content (costly).
  final bool blur;
  final Color? color;
  final String? semanticLabel;

  @override
  Widget build(BuildContext context) {
    final t = context.tokens;
    final br = BorderRadius.circular(radius);
    Widget body = Padding(padding: padding, child: child);
    if (onTap != null) {
      body = InkWell(borderRadius: br, onTap: onTap, child: body);
    }
    Widget card = Material(
      type: MaterialType.transparency,
      child: Ink(
        decoration: BoxDecoration(
          color: color ?? t.glass,
          borderRadius: br,
          border: Border.all(color: t.hairline),
          boxShadow: context.isDark ? null : t.shadow,
        ),
        child: body,
      ),
    );
    if (blur && context.isDark) {
      card = ClipRRect(
        borderRadius: br,
        child: BackdropFilter(
          filter: ImageFilter.blur(sigmaX: BrandGlass.blurSigma, sigmaY: BrandGlass.blurSigma),
          child: card,
        ),
      );
    }
    if (semanticLabel != null) {
      card = Semantics(label: semanticLabel, button: onTap != null, child: card);
    }
    return card;
  }
}

/// Featured panel with the 1.5 px brass-to-accent gradient border (hero KPI).
class FeaturedCard extends StatelessWidget {
  const FeaturedCard({super.key, required this.child, this.padding = const EdgeInsets.all(20)});
  final Widget child;
  final EdgeInsetsGeometry padding;

  @override
  Widget build(BuildContext context) {
    final cs = context.colors;
    final t = context.tokens;
    return DecoratedBox(
      decoration: BoxDecoration(
        borderRadius: BorderRadius.circular(BrandRadii.xl),
        gradient: LinearGradient(
          begin: Alignment.topLeft,
          end: Alignment.bottomRight,
          colors: [cs.primary, cs.primary.withValues(alpha: 0.15), cs.tertiary],
          stops: const [0, 0.55, 1],
        ),
        boxShadow: context.isDark ? null : t.shadow,
      ),
      child: Padding(
        padding: const EdgeInsets.all(1.5),
        child: DecoratedBox(
          decoration: BoxDecoration(color: t.heroSurface, borderRadius: BorderRadius.circular(BrandRadii.xl - 1)),
          child: Padding(padding: padding, child: child),
        ),
      ),
    );
  }
}

/// Soft brass radial glow behind the page header (brandkit canvas glow).
class CanvasGlow extends StatelessWidget {
  const CanvasGlow({super.key});

  @override
  Widget build(BuildContext context) {
    final glow = context.tokens.canvasGlow;
    return IgnorePointer(
      child: Align(
        alignment: const Alignment(1.4, -1.25),
        child: Container(
          width: 340,
          height: 340,
          decoration: BoxDecoration(
            shape: BoxShape.circle,
            gradient: RadialGradient(colors: [glow, glow.withValues(alpha: 0)], stops: const [0, 0.7]),
          ),
        ),
      ),
    );
  }
}

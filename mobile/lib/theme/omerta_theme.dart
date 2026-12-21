import 'package:cupertino_ui/cupertino_ui.dart' show CupertinoPageTransitionsBuilder;
import 'package:flutter/foundation.dart';
import 'package:material_ui/material_ui.dart';

import 'brand_theme.dart';
import 'brand_tokens.dart';
import 'omerta_overrides.dart';

/// App-level semantic tokens on top of the brandkit theme.
///
/// The brandkit status colors are tuned for fills and dark surfaces; on light
/// surfaces text needs darker "ink" variants to reach WCAG AA (4.5:1). Widgets
/// read every color from here or from [ColorScheme], never from hex literals.
@immutable
class OmertaTokens extends ThemeExtension<OmertaTokens> {
  const OmertaTokens({
    required this.positive,
    required this.warning,
    required this.critical,
    required this.info,
    required this.positiveFill,
    required this.warningFill,
    required this.criticalFill,
    required this.infoFill,
    required this.brassFill,
    required this.glass,
    required this.glassStrong,
    required this.hairline,
    required this.hairlineStrong,
    required this.heroSurface,
    required this.raised,
    required this.canvasGlow,
    required this.brassHighlight,
    required this.shadow,
    required this.chartIncome,
    required this.chartExpense,
  });

  /// Text-safe status inks.
  final Color positive;
  final Color warning;
  final Color critical;
  final Color info;

  /// 15 % tinted fills for pills, banners and avatars.
  final Color positiveFill;
  final Color warningFill;
  final Color criticalFill;
  final Color infoFill;
  final Color brassFill;

  /// Translucent surfaces (cards in dark mode, floating navigation).
  final Color glass;
  final Color glassStrong;
  final Color hairline;
  final Color hairlineStrong;

  /// Inner surface of the featured hero card.
  final Color heroSurface;

  /// Opaque raised surface (date chips, progress tracks).
  final Color raised;
  final Color canvasGlow;
  final Color brassHighlight;
  final List<BoxShadow> shadow;

  /// Chart series (validated for CVD separation and contrast on both surfaces).
  final Color chartIncome;
  final Color chartExpense;

  static const dark = OmertaTokens(
    positive: Color(0xFF51DBA4),
    warning: Color(0xFFF5B84A),
    critical: Color(0xFFF47A8E),
    info: Color(0xFF4CDCF6),
    positiveFill: Color(0x2651DBA4),
    warningFill: Color(0x26F59F0A),
    criticalFill: Color(0x24F43E5C),
    infoFill: Color(0x244CDCF6),
    brassFill: Color(0x29D4AE61),
    glass: Color(0xBF1A212D),
    glassStrong: Color(0xB81E2533),
    hairline: Color(0x14FFFFFF),
    hairlineStrong: Color(0x1FFFFFFF),
    heroSurface: Color(0xFF141A26),
    raised: Color(0xFF202027),
    canvasGlow: Color(0x29D4AE61),
    brassHighlight: Color(0xFFE6C784),
    shadow: [BoxShadow(color: Color(0x59000000), blurRadius: 30, offset: Offset(0, 10))],
    chartIncome: Color(0xFF3D86F2),
    chartExpense: Color(0xFFBF9446),
  );

  static const light = OmertaTokens(
    positive: Color(0xFF0D8A5C),
    warning: Color(0xFF9A5B00),
    critical: Color(0xFFC8193A),
    info: Color(0xFF0052BD),
    positiveFill: Color(0x2651DBA4),
    warningFill: Color(0x26F59F0A),
    criticalFill: Color(0x24F43E5C),
    infoFill: Color(0x1F0052BD),
    brassFill: Color(0x29D4AE61),
    glass: Color(0xFFFFFFFF),
    glassStrong: Color(0xD1FFFFFF),
    hairline: Color(0xFFE1E7EF),
    hairlineStrong: Color(0x1F0F172A),
    heroSurface: Color(0xFFFFFFFF),
    raised: Color(0xFFF0F2F4),
    canvasGlow: Color(0x26D4AE61),
    brassHighlight: Color(0xFFB58A35),
    shadow: [BoxShadow(color: Color(0x0D000000), blurRadius: 20, offset: Offset(0, 4))],
    chartIncome: Color(0xFF2563EB),
    chartExpense: Color(0xFFA8761A),
  );

  @override
  OmertaTokens copyWith() => this;

  @override
  OmertaTokens lerp(ThemeExtension<OmertaTokens>? other, double t) {
    if (other is! OmertaTokens) return this;
    Color l(Color a, Color b) => Color.lerp(a, b, t)!;
    return OmertaTokens(
      positive: l(positive, other.positive),
      warning: l(warning, other.warning),
      critical: l(critical, other.critical),
      info: l(info, other.info),
      positiveFill: l(positiveFill, other.positiveFill),
      warningFill: l(warningFill, other.warningFill),
      criticalFill: l(criticalFill, other.criticalFill),
      infoFill: l(infoFill, other.infoFill),
      brassFill: l(brassFill, other.brassFill),
      glass: l(glass, other.glass),
      glassStrong: l(glassStrong, other.glassStrong),
      hairline: l(hairline, other.hairline),
      hairlineStrong: l(hairlineStrong, other.hairlineStrong),
      heroSurface: l(heroSurface, other.heroSurface),
      raised: l(raised, other.raised),
      canvasGlow: l(canvasGlow, other.canvasGlow),
      brassHighlight: l(brassHighlight, other.brassHighlight),
      shadow: t < 0.5 ? shadow : other.shadow,
      chartIncome: l(chartIncome, other.chartIncome),
      chartExpense: l(chartExpense, other.chartExpense),
    );
  }
}

/// Convenience accessors used by every widget.
extension OmertaThemeContext on BuildContext {
  ThemeData get theme => Theme.of(this);
  ColorScheme get colors => Theme.of(this).colorScheme;
  OmertaTokens get tokens => Theme.of(this).extension<OmertaTokens>()!;
  BrandSurfaceExtension get surfaces => Theme.of(this).extension<BrandSurfaceExtension>()!;
  bool get isDark => Theme.of(this).brightness == Brightness.dark;
  TextTheme get text => Theme.of(this).textTheme;
}

/// Tabular monospace style for every amount, percentage, date and count.
TextStyle dataStyle(
  BuildContext context, {
  double size = BrandTypography.sizeSm,
  FontWeight weight = FontWeight.w600,
  Color? color,
}) => BrandTextStyles.data(
  fontSize: size,
  fontWeight: weight,
  color: color ?? context.colors.onSurface,
).copyWith(letterSpacing: size >= 28 ? -0.6 : 0, height: 1.15);

/// Uppercase overline label (section headers, KPI captions).
TextStyle overlineStyle(BuildContext context, {double size = 11}) =>
    TextStyle(fontSize: size, fontWeight: FontWeight.w600, letterSpacing: 0.9, color: context.colors.onSurfaceVariant);

abstract final class OmertaTheme {
  static ThemeData dark() =>
      _decorate(BrandTheme.dark(overrides: omertaDarkOverrides), OmertaTokens.dark, BrandColorsDark.background);

  static ThemeData light() =>
      _decorate(BrandTheme.light(overrides: omertaLightOverrides), OmertaTokens.light, BrandColorsLight.background);

  static ThemeData _decorate(ThemeData base, OmertaTokens t, Color background) {
    final cs = base.colorScheme;
    const sans = BrandTypography.fontSans;
    final text = base.textTheme.apply(fontFamily: sans, bodyColor: cs.onSurface, displayColor: cs.onSurface);
    final textTheme = text.copyWith(
      displaySmall: text.displaySmall?.copyWith(fontSize: 34, fontWeight: FontWeight.w800, letterSpacing: -0.8),
      headlineMedium: text.headlineMedium?.copyWith(fontSize: 30, fontWeight: FontWeight.w800, letterSpacing: -0.6),
      headlineSmall: text.headlineSmall?.copyWith(fontSize: 24, fontWeight: FontWeight.w700, letterSpacing: -0.4),
      titleLarge: text.titleLarge?.copyWith(fontSize: 20, fontWeight: FontWeight.w700, letterSpacing: -0.2),
      titleMedium: text.titleMedium?.copyWith(fontSize: 16, fontWeight: FontWeight.w700),
      titleSmall: text.titleSmall?.copyWith(fontSize: 15, fontWeight: FontWeight.w700),
      bodyLarge: text.bodyLarge?.copyWith(fontSize: 16, fontWeight: FontWeight.w500),
      bodyMedium: text.bodyMedium?.copyWith(fontSize: 14, fontWeight: FontWeight.w500),
      bodySmall: text.bodySmall?.copyWith(fontSize: 12, fontWeight: FontWeight.w500, color: cs.onSurfaceVariant),
      labelLarge: text.labelLarge?.copyWith(fontSize: 14, fontWeight: FontWeight.w700),
      labelMedium: text.labelMedium?.copyWith(fontSize: 12, fontWeight: FontWeight.w600),
      labelSmall: text.labelSmall?.copyWith(fontSize: 11, fontWeight: FontWeight.w600),
    );
    final shape12 = RoundedRectangleBorder(borderRadius: BrandRadii.mdBorder);
    return base.copyWith(
      textTheme: textTheme,
      scaffoldBackgroundColor: background,
      canvasColor: background,
      splashFactory: defaultTargetPlatform == TargetPlatform.iOS ? NoSplash.splashFactory : InkSparkle.splashFactory,
      focusColor: cs.primary.withValues(alpha: 0.24),
      extensions: [...base.extensions.values, t],
      pageTransitionsTheme: const PageTransitionsTheme(
        builders: {
          TargetPlatform.android: PredictiveBackPageTransitionsBuilder(),
          TargetPlatform.iOS: CupertinoPageTransitionsBuilder(),
        },
      ),
      appBarTheme: AppBarTheme(
        backgroundColor: background,
        surfaceTintColor: Colors.transparent,
        foregroundColor: cs.onSurface,
        elevation: 0,
        scrolledUnderElevation: 0,
        centerTitle: false,
        titleTextStyle: textTheme.titleLarge,
      ),
      cardTheme: base.cardTheme.copyWith(
        color: t.glass,
        shape: RoundedRectangleBorder(
          borderRadius: BrandRadii.lgBorder,
          side: BorderSide(color: t.hairline),
        ),
      ),
      filledButtonTheme: FilledButtonThemeData(
        style: FilledButton.styleFrom(
          backgroundColor: cs.primary,
          foregroundColor: cs.onPrimary,
          minimumSize: const Size(44, 48),
          shape: shape12,
          textStyle: textTheme.labelLarge,
        ),
      ),
      outlinedButtonTheme: OutlinedButtonThemeData(
        style: OutlinedButton.styleFrom(
          foregroundColor: cs.onSurface,
          minimumSize: const Size(44, 48),
          side: BorderSide(color: t.hairlineStrong),
          shape: shape12,
          textStyle: textTheme.labelLarge,
        ),
      ),
      textButtonTheme: TextButtonThemeData(
        style: TextButton.styleFrom(
          foregroundColor: cs.primary,
          minimumSize: const Size(44, 44),
          textStyle: textTheme.labelLarge,
        ),
      ),
      iconButtonTheme: IconButtonThemeData(style: IconButton.styleFrom(minimumSize: const Size(44, 44))),
      chipTheme: ChipThemeData(
        backgroundColor: Colors.transparent,
        selectedColor: cs.primary,
        side: BorderSide(color: t.hairlineStrong),
        shape: RoundedRectangleBorder(borderRadius: BrandRadii.fullBorder),
        labelStyle: textTheme.labelMedium,
        secondaryLabelStyle: textTheme.labelMedium?.copyWith(color: cs.onPrimary),
        checkmarkColor: cs.onPrimary,
        padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 6),
      ),
      segmentedButtonTheme: SegmentedButtonThemeData(
        style: SegmentedButton.styleFrom(
          selectedBackgroundColor: cs.primary,
          selectedForegroundColor: cs.onPrimary,
          side: BorderSide(color: t.hairlineStrong),
          textStyle: textTheme.labelMedium,
        ),
      ),
      listTileTheme: ListTileThemeData(
        iconColor: cs.onSurfaceVariant,
        minVerticalPadding: 10,
        titleTextStyle: textTheme.bodyMedium?.copyWith(fontWeight: FontWeight.w600),
        subtitleTextStyle: textTheme.bodySmall,
      ),
      dividerTheme: DividerThemeData(color: t.hairline, thickness: 1, space: 1),
      bottomSheetTheme: BottomSheetThemeData(
        backgroundColor: cs.surfaceContainer,
        surfaceTintColor: Colors.transparent,
        showDragHandle: true,
        dragHandleColor: cs.onSurfaceVariant.withValues(alpha: 0.4),
        shape: RoundedRectangleBorder(borderRadius: BrandRadii.xlBorder),
      ),
      dialogTheme: DialogThemeData(
        backgroundColor: cs.surfaceContainer,
        surfaceTintColor: Colors.transparent,
        shape: RoundedRectangleBorder(borderRadius: BrandRadii.xlBorder),
      ),
      snackBarTheme: SnackBarThemeData(
        behavior: SnackBarBehavior.floating,
        backgroundColor: cs.onSurface,
        contentTextStyle: textTheme.bodyMedium?.copyWith(color: cs.surface),
        shape: RoundedRectangleBorder(borderRadius: BrandRadii.mdBorder),
      ),
      navigationBarTheme: NavigationBarThemeData(
        backgroundColor: cs.surfaceContainerLow,
        surfaceTintColor: Colors.transparent,
        indicatorColor: t.brassFill,
        height: 72,
        labelTextStyle: WidgetStateProperty.resolveWith(
          (s) => textTheme.labelMedium?.copyWith(
            color: s.contains(WidgetState.selected) ? cs.onSurface : cs.onSurfaceVariant,
            fontWeight: s.contains(WidgetState.selected) ? FontWeight.w700 : FontWeight.w500,
          ),
        ),
        iconTheme: WidgetStateProperty.resolveWith(
          (s) => IconThemeData(color: s.contains(WidgetState.selected) ? cs.primary : cs.onSurfaceVariant),
        ),
      ),
      navigationRailTheme: NavigationRailThemeData(
        backgroundColor: cs.surfaceContainerLow,
        indicatorColor: t.brassFill,
        selectedIconTheme: IconThemeData(color: cs.primary),
        unselectedIconTheme: IconThemeData(color: cs.onSurfaceVariant),
        selectedLabelTextStyle: textTheme.labelMedium?.copyWith(fontWeight: FontWeight.w700),
        unselectedLabelTextStyle: textTheme.labelMedium?.copyWith(color: cs.onSurfaceVariant),
      ),
      floatingActionButtonTheme: FloatingActionButtonThemeData(
        backgroundColor: cs.primary,
        foregroundColor: cs.onPrimary,
        elevation: 0,
        shape: RoundedRectangleBorder(borderRadius: BrandRadii.lgBorder),
      ),
      progressIndicatorTheme: ProgressIndicatorThemeData(
        color: cs.primary,
        linearTrackColor: t.raised,
        circularTrackColor: Colors.transparent,
      ),
      switchTheme: SwitchThemeData(
        thumbColor: WidgetStateProperty.resolveWith((s) => s.contains(WidgetState.selected) ? cs.onPrimary : null),
        trackColor: WidgetStateProperty.resolveWith((s) => s.contains(WidgetState.selected) ? cs.primary : null),
      ),
      inputDecorationTheme: base.inputDecorationTheme.copyWith(
        fillColor: t.glass,
        contentPadding: const EdgeInsets.symmetric(horizontal: 14, vertical: 14),
        hintStyle: textTheme.bodyMedium?.copyWith(color: cs.onSurfaceVariant),
        labelStyle: textTheme.bodyMedium?.copyWith(color: cs.onSurfaceVariant),
      ),
    );
  }
}

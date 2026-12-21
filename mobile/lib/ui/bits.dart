import 'package:material_ui/material_ui.dart';

import '../core/format.dart';
import '../theme/brand_tokens.dart';
import '../theme/omerta_theme.dart';

enum Tone { positive, warning, critical, info, brass, neutral }

extension ToneColors on Tone {
  Color ink(BuildContext context) {
    final t = context.tokens;
    return switch (this) {
      Tone.positive => t.positive,
      Tone.warning => t.warning,
      Tone.critical => t.critical,
      Tone.info => t.info,
      Tone.brass => context.colors.primary,
      Tone.neutral => context.colors.onSurfaceVariant,
    };
  }

  Color fill(BuildContext context) {
    final t = context.tokens;
    return switch (this) {
      Tone.positive => t.positiveFill,
      Tone.warning => t.warningFill,
      Tone.critical => t.criticalFill,
      Tone.info => t.infoFill,
      Tone.brass => t.brassFill,
      Tone.neutral => t.raised,
    };
  }
}

/// Brandkit StatusPill: tinted fill, 30 % border, semibold xs label.
class StatusPill extends StatelessWidget {
  const StatusPill(this.label, {super.key, this.tone = Tone.neutral, this.icon});
  final String label;
  final Tone tone;
  final IconData? icon;

  @override
  Widget build(BuildContext context) {
    final ink = tone.ink(context);
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 3),
      decoration: BoxDecoration(
        color: tone.fill(context),
        borderRadius: BrandRadii.fullBorder,
        border: Border.all(color: ink.withValues(alpha: 0.3)),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          if (icon != null) ...[Icon(icon, size: 13, color: ink), const SizedBox(width: 4)],
          Text(
            label,
            style: TextStyle(fontSize: 12, fontWeight: FontWeight.w600, color: ink),
          ),
        ],
      ),
    );
  }
}

/// Rounded-square initial badge (accounts, merchants).
class InitialBadge extends StatelessWidget {
  const InitialBadge(this.text, {super.key, this.tone = Tone.brass, this.size = 40, this.circle = false});
  final String text;
  final Tone tone;
  final double size;
  final bool circle;

  static String initialOf(String? name) {
    final n = (name ?? '').trim();
    if (n.isEmpty) return '?';
    return String.fromCharCode(n.runes.first).toUpperCase();
  }

  @override
  Widget build(BuildContext context) {
    return ExcludeSemantics(
      child: Container(
        width: size,
        height: size,
        alignment: Alignment.center,
        decoration: BoxDecoration(
          color: tone.fill(context),
          borderRadius: circle ? null : BorderRadius.circular(size * 0.3),
          shape: circle ? BoxShape.circle : BoxShape.rectangle,
        ),
        child: Text(
          text,
          style: TextStyle(fontSize: size * 0.33, fontWeight: FontWeight.w800, color: tone.ink(context)),
        ),
      ),
    );
  }
}

/// Amount in tabular mono.
///
/// Option B color rules:
/// - When [colorize] is true (flows/deltas: transactions, cashflow, monthly net, gain):
///   `> 0` positive green, `< 0` critical red, `0` neutral `onSurface`.
/// - When [colorize] is false (balances/holdings):
///   `< 0` critical red, `>= 0` neutral `onSurface`.
class AmountText extends StatelessWidget {
  const AmountText(
    this.minor,
    this.currency, {
    super.key,
    this.size = BrandTypography.sizeSm,
    this.weight = FontWeight.w600,
    this.signed = false,
    this.colorize = false,
    this.compact = false,
    this.color,
    this.textAlign,
  });

  final int minor;
  final String currency;
  final double size;
  final FontWeight weight;
  final bool signed;
  final bool colorize;
  final bool compact;
  final Color? color;
  final TextAlign? textAlign;

  @override
  Widget build(BuildContext context) {
    final locale = Localizations.localeOf(context).toLanguageTag();
    final Color? c;
    if (color != null) {
      c = color;
    } else if (colorize) {
      c = minor > 0 ? context.tokens.positive : (minor < 0 ? context.tokens.critical : context.colors.onSurface);
    } else {
      c = minor < 0 ? context.tokens.critical : context.colors.onSurface;
    }
    return Text(
      Money.format(minor, currency, locale, signed: signed, compact: compact),
      style: dataStyle(context, size: size, weight: weight, color: c),
      textAlign: textAlign,
      maxLines: 1,
      overflow: TextOverflow.fade,
      softWrap: false,
    );
  }
}

/// Large hero amount with a smaller currency symbol (dashboard KPI).
class HeroAmount extends StatelessWidget {
  const HeroAmount(this.minor, this.currency, {super.key, this.size = 40});
  final int minor;
  final String currency;
  final double size;

  @override
  Widget build(BuildContext context) {
    final locale = Localizations.localeOf(context).toLanguageTag();
    final text = Money.format(minor, currency, locale);
    final symbol = text.replaceAll(RegExp(r'[\d.,\s\u00A0\u2212+-]'), '');
    final number = text.replaceAll(symbol, '').trim();
    final symbolFirst = text.trimLeft().replaceAll('\u2212', '').startsWith(symbol);
    // Option B: negative balance is critical, zero/positive stays crisp bold onSurface.
    final big = dataStyle(
      context,
      size: size,
      weight: FontWeight.w700,
      color: minor < 0 ? context.tokens.critical : context.colors.onSurface,
    );
    final small = dataStyle(
      context,
      size: size * 0.55,
      weight: FontWeight.w600,
      color: context.colors.onSurfaceVariant,
    );
    return Semantics(
      label: text,
      excludeSemantics: true,
      child: FittedBox(
        fit: BoxFit.scaleDown,
        alignment: Alignment.centerLeft,
        child: Text.rich(
          TextSpan(
            children: [
              if (symbolFirst) TextSpan(text: '$symbol ', style: small),
              TextSpan(text: number, style: big),
              if (!symbolFirst) TextSpan(text: ' $symbol', style: small),
            ],
          ),
        ),
      ),
    );
  }
}

/// Brandkit ProgressMeter: flat 8 px track with rounded fill.
class ProgressMeter extends StatelessWidget {
  const ProgressMeter({super.key, required this.value, this.tone, this.height = 8, this.gradient = false});
  final double value;
  final Tone? tone;
  final double height;
  final bool gradient;

  @override
  Widget build(BuildContext context) {
    final v = value.clamp(0.0, 1.0);
    final color = tone?.ink(context) ?? context.colors.primary;
    return Semantics(
      value: '${(v * 100).round()} %',
      child: ClipRRect(
        borderRadius: BrandRadii.fullBorder,
        child: SizedBox(
          height: height,
          child: Stack(
            children: [
              Positioned.fill(child: ColoredBox(color: context.tokens.raised)),
              FractionallySizedBox(
                alignment: AlignmentDirectional.centerStart,
                widthFactor: v,
                heightFactor: 1,
                child: DecoratedBox(
                  decoration: BoxDecoration(
                    borderRadius: BrandRadii.fullBorder,
                    color: gradient ? null : color,
                    gradient: gradient ? LinearGradient(colors: [color, context.tokens.brassHighlight]) : null,
                  ),
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}

/// Uppercase overline caption.
class Overline extends StatelessWidget {
  const Overline(this.text, {super.key, this.size = 11});
  final String text;
  final double size;
  @override
  Widget build(BuildContext context) => Text(text.toUpperCase(), style: overlineStyle(context, size: size));
}

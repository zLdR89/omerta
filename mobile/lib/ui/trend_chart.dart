import 'dart:math' as math;

import 'package:material_ui/material_ui.dart';

import '../core/format.dart';
import '../theme/omerta_theme.dart';
import 'adaptive.dart';
import 'common.dart';

class TrendPoint {
  const TrendPoint(this.label, this.value, this.title);

  /// Short x label ("Nov").
  final String label;
  final int value;

  /// Spoken and shown when selected ("November 2026: 1.234,00 €").
  final String title;
}

/// One series over time as a line (with a soft area) or as bars, optional dashed
/// average, recessive grid. Tap or drag to read a point; the last point is shown
/// by default.
class TrendChart extends StatefulWidget {
  const TrendChart({
    super.key,
    required this.points,
    required this.currency,
    this.bars = false,
    this.average,
    this.height = 180,
  });
  final List<TrendPoint> points;
  final String currency;
  final bool bars;
  final int? average;
  final double height;

  @override
  State<TrendChart> createState() => _TrendChartState();
}

class _TrendChartState extends State<TrendChart> {
  int? _sel;

  void _pick(Offset p, double width) {
    final n = widget.points.length;
    if (n == 0) return;
    final plotW = width - _TrendPainter.left - _TrendPainter.right;
    final i = (((p.dx - _TrendPainter.left) / plotW) * n).floor().clamp(0, n - 1);
    if (i != _sel) {
      Haptics.selection();
      setState(() => _sel = i);
    }
  }

  @override
  Widget build(BuildContext context) {
    final pts = widget.points;
    if (pts.isEmpty) return const SizedBox.shrink();
    final sel = (_sel ?? pts.length - 1).clamp(0, pts.length - 1);
    final loc = context.localeTag;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Text(pts[sel].title, style: dataStyle(context, size: 13, weight: FontWeight.w600)),
        const SizedBox(height: 8),
        Semantics(
          label: [
            pts.first.title,
            pts.last.title,
            if (widget.average != null) 'Ø ${Money.format(widget.average!, widget.currency, loc)}',
          ].join(', '),
          child: LayoutBuilder(
            builder: (context, c) => GestureDetector(
              behavior: HitTestBehavior.opaque,
              onTapDown: (d) => _pick(d.localPosition, c.maxWidth),
              onHorizontalDragUpdate: (d) => _pick(d.localPosition, c.maxWidth),
              child: CustomPaint(
                size: Size(c.maxWidth, widget.height),
                painter: _TrendPainter(
                  values: [for (final p in pts) p.value],
                  labels: [for (final p in pts) p.label],
                  bars: widget.bars,
                  average: widget.average,
                  selected: sel,
                  color: context.colors.primary,
                  grid: context.tokens.hairlineStrong,
                  text: context.colors.onSurfaceVariant,
                  ink: context.colors.onSurface,
                  surface: context.colors.surface,
                  axis: (v) => Money.format(v, widget.currency, loc, compact: true),
                  textStyle: dataStyle(context, size: 10, color: context.colors.onSurfaceVariant),
                ),
              ),
            ),
          ),
        ),
      ],
    );
  }
}

class _TrendPainter extends CustomPainter {
  _TrendPainter({
    required this.values,
    required this.labels,
    required this.bars,
    required this.average,
    required this.selected,
    required this.color,
    required this.grid,
    required this.text,
    required this.ink,
    required this.surface,
    required this.axis,
    required this.textStyle,
  });

  static const left = 52.0;
  static const right = 6.0;
  static const top = 8.0;
  static const bottom = 20.0;

  final List<int> values;
  final List<String> labels;
  final bool bars;
  final int? average;
  final int selected;
  final Color color, grid, text, ink, surface;
  final String Function(int) axis;
  final TextStyle textStyle;

  void _text(Canvas c, String s, Offset at, {TextAlign align = TextAlign.left, Color? color}) {
    final tp = TextPainter(
      text: TextSpan(
        text: s,
        style: color == null ? textStyle : textStyle.copyWith(color: color),
      ),
      textDirection: TextDirection.ltr,
    )..layout();
    final dx = switch (align) {
      TextAlign.right => at.dx - tp.width,
      TextAlign.center => at.dx - tp.width / 2,
      _ => at.dx,
    };
    tp.paint(c, Offset(dx, at.dy - tp.height / 2));
  }

  @override
  void paint(Canvas canvas, Size size) {
    var lo = values.reduce(math.min).toDouble();
    var hi = values.reduce(math.max).toDouble();
    if (average != null) hi = math.max(hi, average!.toDouble());
    if (bars) {
      lo = math.min(0, lo);
      hi = math.max(0, hi);
    } else {
      final pad = math.max(math.max((hi - lo) * 0.12, hi.abs() * 0.02), 100);
      lo -= pad;
      hi += pad;
    }
    if (hi <= lo) hi = lo + 100;
    final raw = (hi - lo) / 3;
    final mag = math.pow(10, (math.log(math.max(raw, 1)) / math.ln10).floor()).toDouble();
    final n = raw / mag;
    final step = (n <= 1 ? 1 : (n <= 2 ? 2 : (n <= 5 ? 5 : 10))) * mag;
    lo = (lo / step).floor() * step;
    hi = (hi / step).ceil() * step;

    final plotW = size.width - left - right;
    final plotH = size.height - top - bottom;
    final slot = plotW / values.length;
    double x(int i) => left + slot * i + slot / 2;
    double y(num v) => top + plotH - ((v - lo) / (hi - lo)) * plotH;

    final gridPaint = Paint()
      ..color = grid
      ..strokeWidth = 1;
    for (var v = lo; v <= hi + step / 2; v += step) {
      canvas.drawLine(Offset(left, y(v)), Offset(size.width - right, y(v)), gridPaint);
      _text(canvas, axis(v.round()), Offset(left - 6, y(v)), align: TextAlign.right);
    }

    final fill = Paint()..color = color;
    if (bars) {
      final w = math.min(22.0, slot * 0.62);
      final base = y(0);
      for (var i = 0; i < values.length; i++) {
        final top = y(math.max(values[i], 0));
        final h = (y(values[i]) - base).abs();
        if (values[i] == 0) continue;
        final r = RRect.fromRectAndCorners(
          Rect.fromLTWH(x(i) - w / 2, values[i] >= 0 ? top : base, w, math.max(h, 2)),
          topLeft: const Radius.circular(4),
          topRight: const Radius.circular(4),
        );
        canvas.drawRRect(r, Paint()..color = i == selected ? color : color.withValues(alpha: 0.72));
      }
    } else {
      final path = Path();
      for (var i = 0; i < values.length; i++) {
        i == 0 ? path.moveTo(x(i), y(values[i])) : path.lineTo(x(i), y(values[i]));
      }
      final area = Path.from(path)
        ..lineTo(x(values.length - 1), size.height - bottom)
        ..lineTo(x(0), size.height - bottom)
        ..close();
      canvas.drawPath(
        area,
        Paint()
          ..shader = LinearGradient(
            begin: Alignment.topCenter,
            end: Alignment.bottomCenter,
            colors: [color.withValues(alpha: 0.28), color.withValues(alpha: 0)],
          ).createShader(Rect.fromLTWH(0, top, size.width, plotH)),
      );
      canvas.drawPath(
        path,
        Paint()
          ..color = color
          ..style = PaintingStyle.stroke
          ..strokeWidth = 2
          ..strokeJoin = StrokeJoin.round
          ..strokeCap = StrokeCap.round,
      );
      canvas.drawLine(
        Offset(x(selected), top),
        Offset(x(selected), size.height - bottom),
        Paint()..color = ink.withValues(alpha: 0.2),
      );
      canvas.drawCircle(Offset(x(selected), y(values[selected])), 6, Paint()..color = surface);
      canvas.drawCircle(Offset(x(selected), y(values[selected])), 4.5, fill);
    }

    if (average != null && average! > 0) {
      final ay = y(average!);
      final dash = Paint()
        ..color = ink.withValues(alpha: 0.55)
        ..strokeWidth = 1;
      for (var dx = left; dx < size.width - right; dx += 8) {
        canvas.drawLine(Offset(dx, ay), Offset(math.min(dx + 4, size.width - right), ay), dash);
      }
    }

    final every = (values.length / math.max(3, (plotW / 56).floor())).ceil();
    for (var i = 0; i < labels.length; i++) {
      if ((labels.length - 1 - i) % every != 0) continue;
      _text(canvas, labels[i], Offset(x(i), size.height - bottom / 2 + 2), align: TextAlign.center);
    }
  }

  @override
  bool shouldRepaint(_TrendPainter old) =>
      old.values != values || old.selected != selected || old.color != color || old.average != average;
}

/// Categorical slots 1-4 (validated for CVD separation on both surfaces); values
/// always sit next to them in text, never in the colour alone.
List<Color> seriesColors(BuildContext context) => Theme.of(context).brightness == Brightness.dark
    ? const [Color(0xFF338CED), Color(0xFFE76624), Color(0xFF00A888), Color(0xFFD28E05)]
    : const [Color(0xFF257DE0), Color(0xFFF47230), Color(0xFF00B894), Color(0xFFF2A600)];

/// Parts of a whole as one rounded bar with 2px gaps.
class StackBar extends StatelessWidget {
  const StackBar({super.key, required this.parts, this.height = 14});
  final List<({int minor, Color color})> parts;
  final double height;

  @override
  Widget build(BuildContext context) {
    final shown = parts.where((p) => p.minor > 0).toList();
    if (shown.isEmpty) return const SizedBox.shrink();
    return ClipRRect(
      borderRadius: BorderRadius.circular(height / 2),
      child: SizedBox(
        height: height,
        width: double.infinity,
        child: Row(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            for (var i = 0; i < shown.length; i++) ...[
              if (i > 0) const SizedBox(width: 2),
              Expanded(
                flex: math.max(1, (shown[i].minor ~/ 100)),
                child: ColoredBox(color: shown[i].color),
              ),
            ],
          ],
        ),
      ),
    );
  }
}

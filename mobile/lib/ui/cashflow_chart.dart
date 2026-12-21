import 'package:material_ui/material_ui.dart';

import '../core/format.dart';
import '../theme/omerta_theme.dart';
import 'adaptive.dart';
import 'common.dart';

class CashflowBar {
  const CashflowBar({required this.label, required this.income, required this.expense, this.active = true});
  final String label;

  /// False for context months outside the selected period (drawn faded).
  final bool active;
  final int income; // minor units, >= 0
  final int expense; // minor units, >= 0
}

/// Grouped income/expense bars per month. Tap a month for exact values; a
/// table view is available for screen readers and on demand.
class CashflowChart extends StatefulWidget {
  const CashflowChart({super.key, required this.bars, required this.currency, this.height = 180});
  final List<CashflowBar> bars;
  final String currency;
  final double height;

  @override
  State<CashflowChart> createState() => _CashflowChartState();
}

class _CashflowChartState extends State<CashflowChart> {
  int? _selected;
  bool _table = false;

  @override
  Widget build(BuildContext context) {
    final l = context.l10n;
    final t = context.tokens;
    final loc = context.localeTag;
    final bars = widget.bars;
    final sel = _selected != null && _selected! < bars.length ? bars[_selected!] : null;
    String fmt(int v) => Money.format(v, widget.currency, loc, compact: true);
    Widget legend(Color c, String label) => Row(
      mainAxisSize: MainAxisSize.min,
      children: [
        Container(
          width: 10,
          height: 10,
          decoration: BoxDecoration(color: c, borderRadius: BorderRadius.circular(3)),
        ),
        const SizedBox(width: 6),
        Text(label, style: context.text.bodySmall),
      ],
    );
    final summary = bars
        .map((b) => '${b.label}: ${l.income} ${fmt(b.income)}, ${l.expenses} ${fmt(b.expense)}')
        .join('; ');
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Row(
          children: [
            legend(t.positive, l.income),
            const SizedBox(width: 14),
            legend(t.critical, l.expenses),
            const Spacer(),
            TextButton(
              onPressed: () => setState(() => _table = !_table),
              child: Text(_table ? l.chartShowChart : l.chartShowTable),
            ),
          ],
        ),
        const SizedBox(height: 4),
        if (_table)
          _Table(bars: bars, fmt: fmt)
        else ...[
          SizedBox(
            height: 22,
            child: sel == null
                ? Text(l.chartTapHint, style: context.text.bodySmall)
                : Text.rich(
                    TextSpan(
                      style: dataStyle(context, size: 12, weight: FontWeight.w500),
                      children: [
                        TextSpan(
                          text: '${sel.label}  ',
                          style: context.text.bodySmall?.copyWith(fontWeight: FontWeight.w700),
                        ),
                        TextSpan(text: '${l.income} ${fmt(sel.income)}  '),
                        TextSpan(text: '${l.expenses} ${fmt(sel.expense)}'),
                      ],
                    ),
                  ),
          ),
          Semantics(
            label: l.chartCashflowLabel,
            value: summary,
            child: GestureDetector(
              behavior: HitTestBehavior.opaque,
              onTapDown: (d) {
                final box = context.findRenderObject() as RenderBox?;
                final w = box?.size.width ?? 1;
                final i = (d.localPosition.dx / (w / bars.length)).floor().clamp(0, bars.length - 1);
                Haptics.selection();
                setState(() => _selected = _selected == i ? null : i);
              },
              child: SizedBox(
                height: widget.height,
                child: CustomPaint(
                  size: Size.infinite,
                  painter: _BarsPainter(
                    bars: bars,
                    income: t.positive,
                    expense: t.critical,
                    grid: t.hairline,
                    labelStyle: (context.text.labelSmall ?? const TextStyle()).copyWith(
                      color: context.colors.onSurfaceVariant,
                      fontSize: 11,
                      fontWeight: FontWeight.w600,
                    ),
                    selected: _selected,
                    highlight: t.raised,
                  ),
                ),
              ),
            ),
          ),
        ],
      ],
    );
  }
}

class _Table extends StatelessWidget {
  const _Table({required this.bars, required this.fmt});
  final List<CashflowBar> bars;
  final String Function(int) fmt;

  @override
  Widget build(BuildContext context) {
    final l = context.l10n;
    final style = dataStyle(context, size: 13, weight: FontWeight.w500);
    TableRow row(List<String> cells, {bool header = false}) => TableRow(
      children: [
        for (var i = 0; i < cells.length; i++)
          Padding(
            padding: const EdgeInsets.symmetric(vertical: 6),
            child: Text(
              cells[i],
              textAlign: i == 0 ? TextAlign.left : TextAlign.right,
              style: header ? overlineStyle(context) : (i == 0 ? context.text.bodySmall : style),
            ),
          ),
      ],
    );
    return Table(
      columnWidths: const {0: FlexColumnWidth(1.2)},
      children: [
        row([l.month, l.income, l.expenses, l.net], header: true),
        for (final b in bars) row([b.label, fmt(b.income), fmt(b.expense), fmt(b.income - b.expense)]),
      ],
    );
  }
}

class _BarsPainter extends CustomPainter {
  _BarsPainter({
    required this.bars,
    required this.income,
    required this.expense,
    required this.grid,
    required this.labelStyle,
    required this.highlight,
    this.selected,
  });

  final List<CashflowBar> bars;
  final Color income;
  final Color expense;
  final Color grid;
  final TextStyle labelStyle;
  final Color highlight;
  final int? selected;

  @override
  void paint(Canvas canvas, Size size) {
    if (bars.isEmpty) return;
    const labelH = 20.0;
    final plotH = size.height - labelH;
    var max = 1;
    for (final b in bars) {
      if (b.income > max) max = b.income;
      if (b.expense > max) max = b.expense;
    }
    final gridPaint = Paint()
      ..color = grid
      ..strokeWidth = 1;
    for (var i = 0; i <= 3; i++) {
      final y = plotH - plotH * i / 3;
      canvas.drawLine(Offset(0, y), Offset(size.width, y), gridPaint);
    }
    final slot = size.width / bars.length;
    final barW = (slot * 0.26).clamp(6.0, 22.0);
    const gap = 2.0;
    for (var i = 0; i < bars.length; i++) {
      final cx = slot * i + slot / 2;
      if (selected == i) {
        canvas.drawRRect(
          RRect.fromRectAndRadius(Rect.fromLTWH(slot * i + 4, 0, slot - 8, plotH), const Radius.circular(8)),
          Paint()..color = highlight,
        );
      }
      void bar(double left, int value, Color c) {
        final h = (plotH - 6) * value / max;
        if (h <= 0) return;
        final rect = Rect.fromLTWH(left, plotH - h, barW, h);
        canvas.drawRRect(
          RRect.fromRectAndCorners(rect, topLeft: const Radius.circular(4), topRight: const Radius.circular(4)),
          Paint()..color = c,
        );
      }

      final fade = bars[i].active ? 1.0 : 0.35;
      bar(cx - barW - gap / 2, bars[i].income, income.withValues(alpha: fade));
      bar(cx + gap / 2, bars[i].expense, expense.withValues(alpha: fade));
      final tp = TextPainter(
        text: TextSpan(text: bars[i].label, style: labelStyle),
        textDirection: TextDirection.ltr,
      )..layout();
      tp.paint(canvas, Offset(cx - tp.width / 2, plotH + 5));
    }
  }

  @override
  bool shouldRepaint(_BarsPainter old) =>
      old.bars != bars ||
      old.selected != selected ||
      old.income != income ||
      old.expense != expense ||
      old.labelStyle != labelStyle;
}

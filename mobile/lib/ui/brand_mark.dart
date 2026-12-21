import 'dart:math' as math;

import 'package:material_ui/material_ui.dart';

import '../theme/omerta_theme.dart';

/// Omerta brand mark (outer ring + brass inner arc), geometry from
/// docs/brand/mark-*.svg (viewBox 512). Ring uses the foreground token, the
/// inner arc the brass primary, so it adapts to dark and light themes.
class BrandMark extends StatelessWidget {
  const BrandMark({super.key, this.size = 56, this.ringColor, this.innerColor});
  final double size;
  final Color? ringColor;
  final Color? innerColor;

  @override
  Widget build(BuildContext context) => ExcludeSemantics(
    child: CustomPaint(
      size: Size.square(size),
      painter: _MarkPainter(ring: ringColor ?? context.colors.onSurface, inner: innerColor ?? context.colors.primary),
    ),
  );
}

/// Counter-rotating Omerta vault-dial loading indicator.
///
/// The outer ring turns clockwise while the inner brass arc turns counter-clockwise
/// around their shared (256, 256) centre. Falls back to the static [BrandMark] when
/// the system requests reduced motion.
class BrandSpinner extends StatefulWidget {
  const BrandSpinner({super.key, this.size = 32, this.ringColor, this.innerColor});
  final double size;
  final Color? ringColor;
  final Color? innerColor;

  @override
  State<BrandSpinner> createState() => _BrandSpinnerState();
}

class _BrandSpinnerState extends State<BrandSpinner> with SingleTickerProviderStateMixin {
  late final AnimationController _controller = AnimationController(
    vsync: this,
    duration: const Duration(milliseconds: 2400),
  );

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    if (MediaQuery.disableAnimationsOf(context)) {
      _controller.stop();
    } else if (!_controller.isAnimating) {
      _controller.repeat();
    }
  }

  @override
  void dispose() {
    _controller.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final ring = widget.ringColor ?? context.colors.onSurface;
    final inner = widget.innerColor ?? context.colors.primary;
    if (MediaQuery.disableAnimationsOf(context)) {
      return BrandMark(size: widget.size, ringColor: ring, innerColor: inner);
    }
    return ExcludeSemantics(
      child: AnimatedBuilder(
        animation: _controller,
        builder: (context, _) {
          final t = _controller.value;
          return CustomPaint(
            size: Size.square(widget.size),
            painter: _MarkPainter(ring: ring, inner: inner, outerAngle: t * 2 * math.pi, innerAngle: -t * 4 * math.pi),
          );
        },
      ),
    );
  }
}

class _MarkPainter extends CustomPainter {
  _MarkPainter({required this.ring, required this.inner, this.outerAngle = 0, this.innerAngle = 0});
  final Color ring;
  final Color inner;
  final double outerAngle;
  final double innerAngle;

  static final Path _outerPath = Path()
    ..moveTo(408.4, 168.0)
    ..arcToPoint(const Offset(344.0, 103.6), radius: const Radius.circular(176), largeArc: true)
    ..lineTo(318.0, 148.6)
    ..arcToPoint(const Offset(363.4, 194.0), radius: const Radius.circular(124), largeArc: true, clockwise: false)
    ..close();

  static final Path _innerPath = Path()
    ..moveTo(173.3, 286.1)
    ..arcToPoint(const Offset(225.9, 338.7), radius: const Radius.circular(88), largeArc: true)
    ..lineTo(241.6, 295.5)
    ..arcToPoint(const Offset(216.5, 270.4), radius: const Radius.circular(42), largeArc: true, clockwise: false)
    ..close();

  @override
  void paint(Canvas canvas, Size size) {
    canvas.save();
    canvas.scale(size.width / 512, size.height / 512);
    if (outerAngle != 0) {
      canvas.save();
      canvas.translate(256, 256);
      canvas.rotate(outerAngle);
      canvas.translate(-256, -256);
      canvas.drawPath(_outerPath, Paint()..color = ring);
      canvas.restore();
    } else {
      canvas.drawPath(_outerPath, Paint()..color = ring);
    }
    if (innerAngle != 0) {
      canvas.save();
      canvas.translate(256, 256);
      canvas.rotate(innerAngle);
      canvas.translate(-256, -256);
      canvas.drawPath(_innerPath, Paint()..color = inner);
      canvas.restore();
    } else {
      canvas.drawPath(_innerPath, Paint()..color = inner);
    }
    canvas.restore();
  }

  @override
  bool shouldRepaint(_MarkPainter old) =>
      old.ring != ring || old.inner != inner || old.outerAngle != outerAngle || old.innerAngle != innerAngle;
}

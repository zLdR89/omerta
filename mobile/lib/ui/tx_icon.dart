import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_svg/flutter_svg.dart';
import 'package:material_ui/material_ui.dart';

import '../api/generated/models.dart';
import '../core/demo_logos.dart';
import '../core/session.dart';
import '../data/providers.dart';
import '../data/tx_visual.dart';
import '../theme/omerta_theme.dart';

const _icons = <String, IconData>{
  'banknote': Icons.payments_outlined,
  'home': Icons.home_outlined,
  'zap': Icons.bolt_outlined,
  'shopping-cart': Icons.shopping_cart_outlined,
  'utensils': Icons.restaurant_outlined,
  'car': Icons.directions_car_outlined,
  'repeat': Icons.autorenew_rounded,
  'shield': Icons.shield_outlined,
  'wifi': Icons.wifi_rounded,
  'heart': Icons.favorite_border_rounded,
  'bag': Icons.shopping_bag_outlined,
  'landmark': Icons.account_balance_outlined,
  'arrow-left-right': Icons.swap_horiz_rounded,
  'credit-card': Icons.credit_card_rounded,
  'file-text': Icons.description_outlined,
  'send': Icons.send_outlined,
  'arrow-down-left': Icons.south_west_rounded,
  'circle': Icons.radio_button_unchecked_rounded,
};

/// Round icon for a booking: the merchant's logo if Omerta knows it, else the category
/// icon in its colour, else the kind of booking.
class TxIcon extends ConsumerWidget {
  const TxIcon(this.tx, {super.key, this.size = 40, this.category});

  /// The icon a contract's bookings would get (category, else cost or income).
  factory TxIcon.forContract(Contract c, {double size = 40, Category? category}) {
    final t = DateTime.utc(2000);
    return TxIcon(
      Transaction(
        id: c.id,
        workspaceId: c.workspaceId,
        accountId: '',
        dedupHash: '',
        bookingDate: t,
        amountMinor: c.kind == 'income' ? 1 : -1,
        currency: c.currency,
        status: 'booked',
        isInternalTransfer: false,
        createdAt: t,
        updatedAt: t,
        categoryId: c.categoryId,
        counterpartyName: c.providerName,
        merchantLogo: c.merchantLogo,
      ),
      size: size,
      category: category,
    );
  }
  final Transaction tx;
  final double size;

  /// The category when it is not one of the active workspace (combined views).
  final Category? category;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final cats = ref.watch(categoriesProvider).value ?? const <Category>[];
    final cat = category ?? (tx.categoryId == null ? null : cats.where((c) => c.id == tx.categoryId).firstOrNull);
    final v = txVisual(tx, cat);
    final Color fg;
    final Color bg;
    if (v.color != null) {
      fg = Color(int.parse('FF${v.color!.substring(1)}', radix: 16));
      bg = fg.withValues(alpha: 0.16);
    } else if (v.kind == BookingKind.income) {
      fg = context.tokens.positive;
      bg = fg.withValues(alpha: 0.14);
    } else {
      fg = Theme.of(context).colorScheme.onSurfaceVariant;
      bg = Theme.of(context).colorScheme.surfaceContainerHighest;
    }
    final fallback = ExcludeSemantics(
      child: Container(
        width: size,
        height: size,
        decoration: BoxDecoration(color: bg, shape: BoxShape.circle),
        child: Icon(_icons[v.icon] ?? Icons.radio_button_unchecked_rounded, size: size * 0.48, color: fg),
      ),
    );
    final logo = tx.merchantLogo ?? '';
    final session = ref.watch(sessionProvider);
    if (tx.isInternalTransfer || session == null || !logo.startsWith('/api/v1/merchant-logos/')) return fallback;
    final demoSvg = embeddedDemoLogos?[logo];
    if (embeddedDemoLogos != null && demoSvg == null) return fallback;
    final url = session.baseUrl.resolve(logo).toString();
    final headers = {'Authorization': 'Bearer ${session.token}'};
    final isSvg = logo.endsWith('.svg');
    return ExcludeSemantics(
      child: Container(
        width: size,
        height: size,
        clipBehavior: Clip.antiAlias,
        alignment: Alignment.center,
        decoration: BoxDecoration(
          color: Colors.white,
          shape: BoxShape.circle,
          border: Border.all(color: context.tokens.hairlineStrong),
        ),
        child: demoSvg != null
            ? SvgPicture.string(demoSvg, width: size * 0.5, height: size * 0.5)
            : isSvg
            ? SvgPicture.network(
                url,
                headers: headers,
                width: size * 0.5,
                height: size * 0.5,
                placeholderBuilder: (_) => fallback,
                errorBuilder: (_, _, _) => fallback,
              )
            : Image.network(
                url,
                headers: headers,
                width: size,
                height: size,
                fit: BoxFit.cover,
                errorBuilder: (_, _, _) => fallback,
              ),
      ),
    );
  }
}

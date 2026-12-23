import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_svg/flutter_svg.dart';
import 'package:material_ui/material_ui.dart';

import '../api/generated/models.dart';
import 'common.dart';
import '../core/demo_logos.dart';
import '../core/session.dart';
import '../data/account_view.dart';

/// Card brand or bank logo served by Omerta (with the device token), else a monogram with a stable
/// colour per bank.
class BankAvatar extends ConsumerWidget {
  const BankAvatar(this.account, {super.key, this.size = 40});
  final Account account;
  final double size;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final logo = account.bankLogo ?? '';
    final session = ref.watch(sessionProvider);
    final demoSvg = embeddedDemoLogos?[logo];
    if (embeddedDemoLogos != null && demoSvg == null) return _monogram(context);
    if (session != null && (logo.startsWith('/api/v1/bank-logos/') || logo.startsWith('/api/v1/merchant-logos/'))) {
      return ExcludeSemantics(
        child: Container(
          width: size,
          height: size,
          clipBehavior: Clip.antiAlias,
          padding: EdgeInsets.all(size * 0.08),
          decoration: BoxDecoration(color: Colors.white, borderRadius: BorderRadius.circular(size * 0.28)),
          child: demoSvg != null
              ? SvgPicture.string(demoSvg, fit: BoxFit.contain)
              : logo.endsWith('.svg')
              ? SvgPicture.network(
                  session.baseUrl.resolve(logo).toString(),
                  headers: {'Authorization': 'Bearer ${session.token}'},
                  fit: BoxFit.contain,
                  placeholderBuilder: _monogram,
                  errorBuilder: (context, _, _) => _monogram(context),
                )
              : Image.network(
                  session.baseUrl.resolve(logo).toString(),
                  headers: {'Authorization': 'Bearer ${session.token}'},
                  fit: BoxFit.contain,
                  errorBuilder: (context, _, _) => _monogram(context),
                ),
        ),
      );
    }
    return _monogram(context);
  }

  Widget _monogram(BuildContext context) {
    final l = context.l10n;
    final mono = bankMonogram(account, l.accountType);
    final hue = bankHue((account.bankName ?? '').isNotEmpty ? account.bankName! : mono).toDouble();
    return ExcludeSemantics(
      child: Container(
        width: size,
        height: size,
        alignment: Alignment.center,
        decoration: BoxDecoration(
          color: HSLColor.fromAHSL(1, hue, 0.45, 0.38).toColor(),
          borderRadius: BorderRadius.circular(size * 0.28),
        ),
        child: Text(
          mono,
          maxLines: 1,
          style: TextStyle(
            fontSize: size * (mono.length > 2 ? 0.26 : 0.33),
            fontWeight: FontWeight.w800,
            color: Colors.white,
          ),
        ),
      ),
    );
  }
}

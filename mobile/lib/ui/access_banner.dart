import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../data/providers.dart';
import '../theme/omerta_theme.dart';
import 'common.dart';

/// Says why editing is missing: a viewer, or accounts someone else shares.
class AccessBanner extends ConsumerWidget {
  const AccessBanner({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final access = ref.watch(accessProvider);
    final share = access.share;
    if (share == null && !access.readOnly) return const SizedBox.shrink();
    final l = context.l10n;
    final text = share == null
        ? l.bannerViewer
        : access.readOnly
        ? l.bannerShareView(share.sharedBy)
        : l.bannerShareEdit(share.sharedBy);
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 10),
      decoration: BoxDecoration(
        color: context.tokens.infoFill,
        borderRadius: BorderRadius.circular(12),
        border: Border.all(color: context.tokens.info.withValues(alpha: 0.3)),
      ),
      child: Row(
        children: [
          Icon(share == null ? Icons.visibility_outlined : Icons.share_rounded, size: 18, color: context.tokens.info),
          const SizedBox(width: 10),
          Expanded(child: Text(text, style: context.text.bodySmall)),
        ],
      ),
    );
  }
}

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';
import 'package:url_launcher/url_launcher.dart';

import '../../api/generated/models.dart';
import '../../core/app_info.dart';
import '../../core/app_lock.dart';
import '../../core/clock.dart';
import '../../core/embed_demo.dart';
import '../../core/format.dart';
import '../../core/preferences.dart';
import '../../core/session.dart';
import '../../data/ai.dart';
import '../../data/providers.dart';
import '../../data/views.dart';
import '../../theme/omerta_theme.dart';
import '../../ui/access_banner.dart';
import '../../ui/bits.dart';
import '../../ui/brand_mark.dart';
import '../../ui/common.dart';
import '../../ui/glass.dart';
import '../../ui/page.dart';
import '../../ui/top_bar.dart';
import '../ask/ask_sheet.dart';
import '../transactions/open_merchants_sheet.dart';

class MoreScreen extends ConsumerWidget {
  const MoreScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = context.l10n;
    final session = ref.watch(sessionProvider);
    final me = ref.watch(meProvider).value;
    final prefs = ref.watch(preferencesProvider);
    final access = ref.watch(accessProvider);
    // In a combined view only what belongs to the user or the app: the rest is per workspace.
    final inView = ref.watch(activeViewProvider) != null;
    final lock = ref.watch(appLockProvider);
    final workspaces = ref.watch(workspacesProvider).value ?? const <Workspace>[];
    final holdings = ref.watch(holdingsProvider).value;
    final nw = ref.watch(netWorthProvider).value;
    final cur = ref.watch(activeWorkspaceProvider)?.defaultCurrency ?? 'EUR';
    final connections = ref.watch(connectionsProvider).value ?? const <Connection>[];
    final openBookings = ref.watch(uncategorizedProvider).value?.length ?? 0;
    final now = AppClock.now();
    final expiring = (access.manage ? connections : const <Connection>[])
        .where((c) => c.consentExpiresAt != null && c.consentExpiresAt!.difference(now).inDays <= 14)
        .map((c) => c.consentExpiresAt!.difference(now).inDays)
        .fold<int?>(null, (a, b) => a == null || b < a ? b : a);

    final netWorthText = nw == null
        ? null
        : Money.format(nw.consolidated?.totalNetWorthMinor ?? 0, cur, context.localeTag, compact: true);
    return OmertaPage(
      title: l.navMore,
      topBar: const MobileTopBar(),
      onRefresh: () async {
        ref.invalidate(meProvider);
        refreshWorkspaceData(ref);
      },
      slivers: [
        SliverBox(
          GlassCard(
            child: Row(
              children: [
                InitialBadge(
                  InitialBadge.initialOf((me?.displayName ?? '').isEmpty ? me?.email : me!.displayName),
                  size: 48,
                  circle: true,
                ),
                const SizedBox(width: 14),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(
                        [
                          if ((me?.displayName ?? '').isNotEmpty)
                            me!.displayName!
                          else if (me != null && me.email.isNotEmpty)
                            me.email.split('@').first,
                          if (me != null) l.role(me.role),
                        ].join(' · '),
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: context.text.titleSmall,
                      ),
                      const SizedBox(height: 2),
                      Text(
                        session?.host ?? '',
                        style: dataStyle(
                          context,
                          size: 12,
                          weight: FontWeight.w500,
                          color: context.colors.onSurfaceVariant,
                        ),
                      ),
                    ],
                  ),
                ),
                StatusPill(
                  session?.demo == true ? l.demoMode : l.connected,
                  tone: session?.demo == true ? Tone.info : Tone.positive,
                ),
              ],
            ),
          ),
        ),
        if (!inView && (access.isShare || access.readOnly)) const SliverBox(AccessBanner()),
        if (!inView && !access.isShare)
          SliverBox(
            _Group(
              title: l.moreFinance,
              rows: [
                _Row(
                  icon: Icons.show_chart_rounded,
                  title: l.portfolioTitle,
                  subtitle: [?netWorthText, if (holdings != null) l.positions(holdings.length)].join(' · '),
                  route: '/more/portfolio',
                ),
                if (ref.watch(aiQuestionsProvider))
                  _Row(
                    icon: Icons.question_answer_outlined,
                    title: l.askTitle,
                    subtitle: l.askSubtitle,
                    onTap: () => showAskSheet(context),
                  ),
                if (access.edit)
                  _Row(
                    icon: Icons.storefront_outlined,
                    title: l.merchantsTitle,
                    subtitle: openBookings > 0 ? l.aiBannerTitle(openBookings) : '',
                    onTap: () => showOpenMerchantsSheet(context),
                  ),
                if (access.manage)
                  _Row(
                    icon: Icons.upload_file_outlined,
                    title: l.importTitle,
                    subtitle: l.importSubtitle,
                    route: '/more/import',
                  ),
              ],
            ),
          ),
        SliverBox(
          _Group(
            title: l.moreAdmin,
            rows: [
              if (!inView && access.manage)
                _Row(
                  icon: Icons.account_balance_outlined,
                  title: l.connectionsTitle,
                  subtitle: expiring != null ? l.consentExpiresIn(expiring) : l.connectionsCount(connections.length),
                  subtitleTone: expiring != null ? Tone.warning : null,
                  route: '/more/connections',
                  admin: true,
                ),
              _Row(
                icon: Icons.group_outlined,
                title: l.workspacesTitle,
                subtitle: l.workspacesCount(workspaces.length),
                route: '/more/workspaces',
              ),
              if (!inView && !access.isShare)
                _Row(
                  icon: Icons.person_add_alt_1_outlined,
                  title: l.membersTitle,
                  subtitle: l.membersSubtitle,
                  route: '/more/members',
                  admin: access.manage,
                ),
              if (!inView && !access.isShare)
                _Row(icon: Icons.rule_rounded, title: l.rulesTitle, subtitle: l.rulesSubtitle, route: '/more/rules'),
              _Row(
                icon: Icons.notifications_none_rounded,
                title: l.notificationsTitle,
                subtitle: l.notificationsSubtitle,
                route: '/more/notifications',
              ),
              if (!inView && access.manage)
                _Row(
                  icon: Icons.auto_awesome_outlined,
                  title: l.aiTitle,
                  subtitle: l.aiSubtitle,
                  route: '/more/ai',
                  admin: true,
                ),
            ],
          ),
        ),
        SliverBox(
          _Group(
            title: l.moreApp,
            rows: [
              _Row(
                icon: Icons.shield_outlined,
                title: l.securityTitle,
                subtitle: lock.configured ? l.securitySubtitle(prefs.lockAfter.inMinutes) : l.securityLockOff,
                route: '/more/security',
              ),
              _Row(
                icon: Icons.contrast_rounded,
                title: l.appearanceTitle,
                subtitle: '${l.themeName(prefs.themeMode.name)} · ${l.languageName(prefs.localeCode ?? 'system')}',
                route: '/more/appearance',
              ),
            ],
          ),
        ),
        SliverBox(
          Padding(
            padding: const EdgeInsets.only(top: 12, bottom: 4),
            child: Opacity(
              opacity: 0.45,
              child: Column(
                children: [
                  const BrandMark(size: 24),
                  const SizedBox(height: 6),
                  Text(
                    'Omerta · v${AppInfo.version}',
                    style: dataStyle(
                      context,
                      size: 11,
                      weight: FontWeight.w500,
                      color: context.colors.onSurfaceVariant,
                    ),
                  ),
                ],
              ),
            ),
          ),
        ),
        // The landing page around the embedded demo has its own support section.
        if (AppInfo.supportLink && !EmbedDemoConfig.active.embed)
          SliverBox(
            Center(
              child: TextButton(
                onPressed: () => launchUrl(
                  AppInfo.supportUrl(Localizations.localeOf(context).languageCode),
                  mode: LaunchMode.externalApplication,
                ),
                style: TextButton.styleFrom(
                  foregroundColor: context.colors.onSurfaceVariant,
                  textStyle: context.text.bodySmall,
                ),
                child: Text(l.supportOmerta),
              ),
            ),
          ),
      ],
    );
  }
}

class _Group extends StatelessWidget {
  const _Group({required this.title, required this.rows});
  final String title;
  final List<_Row> rows;

  @override
  Widget build(BuildContext context) => Column(
    crossAxisAlignment: CrossAxisAlignment.stretch,
    children: [
      GroupHeader(title),
      GlassCard(
        padding: const EdgeInsets.symmetric(horizontal: 4, vertical: 2),
        child: Column(
          children: [
            for (var i = 0; i < rows.length; i++) ...[
              if (i > 0) Divider(height: 1, indent: 60, color: context.tokens.hairline),
              rows[i],
            ],
          ],
        ),
      ),
    ],
  );
}

class _Row extends StatelessWidget {
  const _Row({
    required this.icon,
    required this.title,
    this.route,
    this.onTap,
    this.subtitle = '',
    this.admin = false,
    this.subtitleTone,
  });
  final IconData icon;
  final String title;
  final String subtitle;
  final String? route;
  final VoidCallback? onTap;
  final bool admin;
  final Tone? subtitleTone;

  @override
  Widget build(BuildContext context) {
    final l = context.l10n;
    return ListTile(
      minTileHeight: 56,
      shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(12)),
      leading: Container(
        width: 36,
        height: 36,
        decoration: BoxDecoration(color: context.tokens.raised, borderRadius: BorderRadius.circular(10)),
        child: Icon(icon, size: 20, color: context.colors.onSurface),
      ),
      title: Text(title),
      subtitle: subtitle.isEmpty
          ? null
          : Text(subtitle, style: subtitleTone == null ? null : TextStyle(color: subtitleTone!.ink(context))),
      trailing: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          if (admin)
            Tooltip(
              message: l.adminRequiresBiometric,
              child: Icon(
                Icons.fingerprint_rounded,
                size: 18,
                color: context.colors.onSurfaceVariant,
                semanticLabel: l.adminRequiresBiometric,
              ),
            ),
          const Icon(Icons.chevron_right_rounded),
        ],
      ),
      onTap: onTap ?? () => context.go(route!),
    );
  }
}

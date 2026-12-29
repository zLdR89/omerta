import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../api/generated/models.dart';
import '../core/app_lock.dart';
import '../core/pairing.dart';
import '../core/session.dart';
import '../features/alerts/alerts_screen.dart';
import '../features/analytics/analytics_screen.dart';
import '../features/contracts/contracts_screen.dart';
import '../features/dashboard/dashboard_screen.dart';
import '../features/import/import_screen.dart';
import '../features/more/more_screen.dart';
import '../features/portfolio/portfolio_screen.dart';
import '../features/search/search_screen.dart';
import '../features/settings/ai_provider_screen.dart';
import '../features/settings/ai_screen.dart';
import '../features/settings/appearance_screen.dart';
import '../features/settings/connections_screen.dart';
import '../features/settings/members_screen.dart';
import '../features/settings/notifications_screen.dart';
import '../features/settings/rules_screen.dart';
import '../features/settings/security_screen.dart';
import '../features/settings/workspaces_screen.dart';
import '../features/setup/code_screen.dart';
import '../features/setup/invite_screen.dart';
import '../features/setup/scan_screen.dart';
import '../features/setup/secure_screen.dart';
import '../features/setup/welcome_screen.dart';
import '../features/transactions/transaction_detail.dart';
import '../features/transactions/transactions_screen.dart';
import '../features/views/view_screens.dart';
import 'shell.dart';

/// Bridges Riverpod state into go_router's refresh mechanism.
class _RouterRefresh extends ChangeNotifier {
  _RouterRefresh(Ref ref) {
    ref.listen(sessionProvider, (_, _) => notifyListeners());
    ref.listen(appLockProvider.select((s) => s.configured), (_, _) => notifyListeners());
  }
}

/// Maps OS deep links (`omerta://pair?...`, `omerta://invite?...`) onto in-app routes.
String? mapDeepLink(Uri uri) {
  if (uri.scheme == 'omerta' && uri.host == 'pair') {
    return Uri(path: '/setup/code', queryParameters: uri.queryParameters).toString();
  }
  if (uri.scheme == 'omerta' && uri.host == 'invite') {
    return Uri(path: '/invite', queryParameters: uri.queryParameters).toString();
  }
  return null;
}

InviteLink? _inviteOf(Uri uri) => InviteLink.of(uri.queryParameters['url'], uri.queryParameters['secret']);

final routerProvider = Provider<GoRouter>((ref) {
  final refresh = _RouterRefresh(ref);
  ref.onDispose(refresh.dispose);
  return GoRouter(
    initialLocation: '/',
    refreshListenable: refresh,
    redirect: (context, state) {
      final link = mapDeepLink(state.uri);
      if (link != null) return link;
      final session = ref.read(sessionProvider);
      final lockReady = ref.read(appLockProvider).configured;
      final loc = state.matchedLocation;
      final inSetup = loc.startsWith('/setup');
      // Not connected yet: the invite connects the app as well.
      if (session == null && loc == '/invite') return state.uri.replace(path: '/setup/invite').toString();
      if (session == null) return inSetup && loc != '/setup/secure' ? null : '/setup';
      if (!lockReady && !session.demo) return loc == '/setup/secure' ? null : '/setup/secure';
      if (inSetup) return '/';
      return null;
    },
    routes: [
      GoRoute(
        path: '/setup',
        builder: (c, s) => const WelcomeScreen(),
        routes: [
          GoRoute(path: 'scan', builder: (c, s) => const ScanScreen()),
          GoRoute(
            path: 'code',
            builder: (c, s) => CodeEntryScreen(
              initialServer: s.uri.queryParameters['url'],
              initialSecret: s.uri.queryParameters['secret'],
            ),
          ),
          GoRoute(
            path: 'invite',
            builder: (c, s) => InviteScreen(link: _inviteOf(s.uri)),
          ),
          GoRoute(path: 'secure', builder: (c, s) => const SecureSetupScreen()),
        ],
      ),
      GoRoute(
        path: '/invite',
        builder: (c, s) => InviteScreen(link: _inviteOf(s.uri)),
      ),
      GoRoute(path: '/search', builder: (c, s) => const SearchScreen()),
      GoRoute(path: '/alerts', builder: (c, s) => const AlertsScreen()),
      // The same pages opened from another tab: pushed over the tabs, so Back returns there.
      GoRoute(path: '/open/portfolio', builder: (c, s) => const PortfolioScreen()),
      GoRoute(path: '/open/connections', builder: (c, s) => const ConnectionsScreen()),
      GoRoute(path: '/open/import', builder: (c, s) => const ImportScreen()),
      StatefulShellRoute.indexedStack(
        builder: (c, s, shell) => AppShell(shell: shell),
        branches: [
          StatefulShellBranch(
            routes: [
              GoRoute(
                path: '/',
                builder: (c, s) => const ViewOr(view: ViewOverviewScreen(), workspace: DashboardScreen()),
              ),
            ],
          ),
          StatefulShellBranch(
            routes: [
              GoRoute(
                path: '/transactions',
                builder: (c, s) => const ViewOr(view: ViewTransactionsScreen(), workspace: TransactionsScreen()),
                routes: [
                  GoRoute(
                    path: ':id',
                    builder: (c, s) =>
                        TransactionDetailPage(id: s.pathParameters['id']!, initial: s.extra as Transaction?),
                  ),
                ],
              ),
            ],
          ),
          StatefulShellBranch(
            routes: [
              GoRoute(
                path: '/contracts',
                builder: (c, s) => const ViewOr(view: ViewContractsScreen(), workspace: ContractsScreen()),
              ),
            ],
          ),
          StatefulShellBranch(
            routes: [
              GoRoute(
                path: '/analytics',
                builder: (c, s) => const ViewOr(view: ViewAnalyticsScreen(), workspace: AnalyticsScreen()),
              ),
            ],
          ),
          StatefulShellBranch(
            routes: [
              GoRoute(
                path: '/more',
                builder: (c, s) => const MoreScreen(),
                routes: [
                  GoRoute(path: 'portfolio', builder: (c, s) => const PortfolioScreen()),
                  GoRoute(path: 'import', builder: (c, s) => const ImportScreen()),
                  GoRoute(path: 'connections', builder: (c, s) => const ConnectionsScreen()),
                  GoRoute(path: 'workspaces', builder: (c, s) => const WorkspacesScreen()),
                  GoRoute(path: 'members', builder: (c, s) => const MembersScreen()),
                  GoRoute(path: 'rules', builder: (c, s) => const RulesScreen()),
                  GoRoute(path: 'notifications', builder: (c, s) => const NotificationsScreen()),
                  GoRoute(
                    path: 'ai',
                    builder: (c, s) => const AiScreen(),
                    routes: [GoRoute(path: 'provider', builder: (c, s) => const AiProviderScreen())],
                  ),
                  GoRoute(
                    path: 'security',
                    builder: (c, s) => const SecurityScreen(),
                    routes: [GoRoute(path: 'lock', builder: (c, s) => const SecureSetupScreen())],
                  ),
                  GoRoute(path: 'appearance', builder: (c, s) => const AppearanceScreen()),
                ],
              ),
            ],
          ),
        ],
      ),
    ],
  );
});

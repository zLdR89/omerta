import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../../api/generated/models.dart';
import '../../core/api.dart';
import '../../data/providers.dart';
import '../../ui/bits.dart';
import '../../ui/common.dart';
import '../../ui/glass.dart';
import '../contracts/contract_sheet.dart';
import '../transactions/tx_common.dart';

final _queryProvider = NotifierProvider<_Query, String>(_Query.new);

class _Query extends Notifier<String> {
  @override
  String build() => '';
  void set(String q) => state = q;
}

final _txResultsProvider = FutureProvider.autoDispose<List<Transaction>>((ref) async {
  final q = ref.watch(_queryProvider);
  final ws = ref.watch(activeWorkspaceProvider);
  if (q.length < 2 || ws == null) return const [];
  return (await ref.api.listTransactions(ws.id, search: q, limit: 30)).transactions;
});

/// Global search: transactions (server-side), contracts and accounts (local).
class SearchScreen extends ConsumerStatefulWidget {
  const SearchScreen({super.key});
  @override
  ConsumerState<SearchScreen> createState() => _SearchScreenState();
}

class _SearchScreenState extends ConsumerState<SearchScreen> {
  final _controller = TextEditingController();
  Timer? _debounce;

  @override
  void dispose() {
    _debounce?.cancel();
    _controller.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final l = context.l10n;
    final q = ref.watch(_queryProvider).toLowerCase();
    final contracts = (ref.watch(contractsProvider).value ?? const <Contract>[])
        .where((c) => q.length >= 2 && (c.name.toLowerCase().contains(q) || c.providerName.toLowerCase().contains(q)))
        .toList();
    final accounts = (ref.watch(accountsProvider).value ?? const <Account>[])
        .where((a) => q.length >= 2 && a.name.toLowerCase().contains(q))
        .toList();
    final tx = ref.watch(_txResultsProvider);
    final cats = ref.watch(categoryNamesProvider);
    final byId = ref.watch(accountsByIdProvider);
    return Scaffold(
      appBar: AppBar(
        titleSpacing: 0,
        title: TextField(
          controller: _controller,
          autofocus: true,
          textInputAction: TextInputAction.search,
          decoration: InputDecoration(hintText: l.searchHint, border: InputBorder.none, filled: false),
          onChanged: (v) {
            _debounce?.cancel();
            _debounce = Timer(const Duration(milliseconds: 300), () => ref.read(_queryProvider.notifier).set(v.trim()));
          },
        ),
        actions: [
          if (_controller.text.isNotEmpty)
            IconButton(
              tooltip: l.reset,
              onPressed: () {
                _controller.clear();
                ref.read(_queryProvider.notifier).set('');
              },
              icon: const Icon(Icons.close_rounded),
            ),
        ],
      ),
      body: q.length < 2
          ? EmptyState(icon: Icons.search_rounded, title: l.searchTitle, message: l.searchIntro)
          : ListView(
              padding: const EdgeInsets.fromLTRB(16, 8, 16, 32),
              children: [
                if (accounts.isNotEmpty) ...[
                  GroupHeader(l.accounts),
                  GlassCard(
                    padding: const EdgeInsets.symmetric(horizontal: 4),
                    child: Column(
                      children: [
                        for (final a in accounts)
                          ListTile(
                            leading: InitialBadge(InitialBadge.initialOf(a.name), tone: Tone.brass),
                            title: Text(a.name),
                            trailing: AmountText(a.balanceMinor, a.currency),
                            onTap: () => context.go('/transactions?account=${a.id}'),
                          ),
                      ],
                    ),
                  ),
                ],
                if (contracts.isNotEmpty) ...[
                  GroupHeader(l.navContracts),
                  GlassCard(
                    padding: const EdgeInsets.symmetric(horizontal: 4),
                    child: Column(
                      children: [
                        for (final c in contracts)
                          ListTile(
                            leading: InitialBadge(InitialBadge.initialOf(c.name)),
                            title: Text(c.name),
                            subtitle: Text(l.contractInterval(c.interval)),
                            trailing: AmountText(c.amountMinor, c.currency),
                            onTap: () => showContractSheet(context, c),
                          ),
                      ],
                    ),
                  ),
                ],
                GroupHeader(l.navTransactions),
                AsyncBody<List<Transaction>>(
                  value: tx,
                  onRetry: () => ref.invalidate(_txResultsProvider),
                  loading: const SkeletonList(rows: 4),
                  builder: (list) => list.isEmpty
                      ? EmptyState(icon: Icons.receipt_long_outlined, title: l.txNone)
                      : GlassCard(
                          padding: const EdgeInsets.symmetric(horizontal: 4),
                          child: Column(
                            children: [
                              for (final t in list)
                                ListTile(
                                  leading: InitialBadge(InitialBadge.initialOf(txTitle(context, t)), tone: txTone(t)),
                                  title: Text(txTitle(context, t), maxLines: 1, overflow: TextOverflow.ellipsis),
                                  subtitle: Text(
                                    txSubtitle(context, t, cats, byId),
                                    maxLines: 1,
                                    overflow: TextOverflow.ellipsis,
                                  ),
                                  trailing: AmountText(t.amountMinor, t.currency, signed: true, colorize: true),
                                  onTap: () => context.push('/transactions/${t.id}', extra: t),
                                ),
                            ],
                          ),
                        ),
                ),
              ],
            ),
    );
  }
}

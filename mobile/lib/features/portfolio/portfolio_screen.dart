import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../dashboard/workspace_switcher.dart';

import '../../api/generated/models.dart';
import '../../core/api.dart';
import '../../core/format.dart';
import '../../data/providers.dart';
import '../../theme/omerta_theme.dart';
import '../../ui/admin.dart';
import '../../ui/bits.dart';
import '../../ui/brand_mark.dart';
import '../../ui/common.dart';
import '../../ui/glass.dart';
import '../../ui/page.dart';
import '../../ui/sheets.dart';

class PortfolioScreen extends ConsumerWidget {
  const PortfolioScreen({super.key});

  /// Adds a holding, or edits [existing].
  Future<void> addHolding(BuildContext context, WidgetRef ref, {HoldingDetail? existing}) async {
    final l = context.l10n;
    final input = await showOmertaSheet<_HoldingInput>(
      context,
      initial: 0.85,
      detents: const [0.85, 0.94],
      builder: (ctx, scroll) => _HoldingForm(scroll: scroll, existing: existing),
    );
    if (input == null || !context.mounted) return;
    final ws = ref.read(activeWorkspaceProvider)!;
    final api = ref.read(apiProvider)!;
    final ok = await runAdmin<bool>(
      context,
      ref,
      title: existing == null ? l.holdingAdd : l.holdingEdit,
      subject: input.name,
      action: () async {
        if (existing == null) {
          await api.createHolding(
            ws.id,
            body: HoldingCreateRequest(
              isin: input.isin,
              securityName: input.name,
              assetClass: input.assetClass,
              quantityMicros: input.quantityMicros,
              avgCostMinor: input.avgCostMinor,
              marketValueMinor: input.marketValueMinor,
              lastPriceMinor: input.lastPriceMinor,
              currency: ws.defaultCurrency,
            ),
          );
        } else {
          await api.updateHolding(
            ws.id,
            existing.id,
            body: HoldingUpdateRequest(
              securityId: existing.securityId,
              accountId: existing.accountId,
              personId: existing.personId,
              quantityMicros: input.quantityMicros,
              avgCostMinor: input.avgCostMinor,
              marketValueMinor: input.marketValueMinor,
              currency: existing.currency,
            ),
          );
        }
        return true;
      },
    );
    if (ok == true) {
      ref.invalidate(holdingsProvider);
      ref.invalidate(netWorthProvider);
    }
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final l = context.l10n;
    return OmertaPage(
      title: l.portfolioTitle,
      onRefresh: () async => refresh(ref),
      actions: [
        const Center(child: ActivePersonChip()),
        if (ref.watch(accessProvider).manage)
          IconButton(
            tooltip: l.holdingAdd,
            onPressed: () => addHolding(context, ref),
            icon: const Icon(Icons.add_rounded),
          ),
      ],
      slivers: slivers(context, ref),
    );
  }

  void refresh(WidgetRef ref) {
    ref.invalidate(netWorthProvider);
    ref.invalidate(holdingsProvider);
  }

  /// Net worth and holdings; also shown under Analytics → Wealth.
  List<Widget> slivers(BuildContext context, WidgetRef ref) {
    final l = context.l10n;
    final cur = ref.watch(activeWorkspaceProvider)?.defaultCurrency ?? 'EUR';
    final nw = ref.watch(netWorthProvider);
    final holdings = ref.watch(holdingsProvider);
    return [
      SliverBox(
        FeaturedCard(
          child: AsyncBody<GetNetWorthResponse>(
            value: nw,
            onRetry: () => ref.invalidate(netWorthProvider),
            loading: const SizedBox(height: 120, child: Center(child: BrandSpinner(size: 36))),
            builder: (r) {
              final c = r.consolidated;
              final one = r.netWorth.where((n) => n.currency == cur).firstOrNull;
              final total = c?.totalNetWorthMinor ?? one?.totalNetWorthMinor ?? 0;
              final cash = c?.cashBalanceMinor ?? one?.cashBalanceMinor ?? 0;
              final market = c?.portfolioMarketMinor ?? one?.portfolioMarketMinor ?? 0;
              final gain = c?.portfolioGainMinor ?? one?.portfolioGainMinor ?? 0;
              final gainBp = c?.portfolioGainBps ?? one?.portfolioGainBps ?? 0;
              Widget kv(String k, Widget v) => Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [Overline(k, size: 10), const SizedBox(height: 4), v],
                ),
              );
              return Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  Overline(l.dashNetWorth),
                  const SizedBox(height: 10),
                  HeroAmount(total, cur, size: 34),
                  const SizedBox(height: 16),
                  Row(
                    children: [
                      kv(l.netWorthCash, AmountText(cash, cur, compact: true)),
                      kv(l.netWorthPortfolio, AmountText(market, cur, compact: true)),
                      kv(
                        l.netWorthGain,
                        Text(
                          '${Money.format(gain, cur, context.localeTag, signed: true, compact: true)} · ${Money.percentFromBasisPoints(gainBp, context.localeTag, signed: true)}',
                          style: dataStyle(
                            context,
                            size: 13,
                            color: gain >= 0 ? context.tokens.positive : context.tokens.critical,
                          ),
                        ),
                      ),
                    ],
                  ),
                  if ((c?.missingCurrencies ?? const []).isNotEmpty) ...[
                    const SizedBox(height: 10),
                    Text(
                      l.netWorthMissingFx(c!.missingCurrencies!.join(', ')),
                      style: context.text.bodySmall?.copyWith(color: context.tokens.warning),
                    ),
                  ],
                ],
              );
            },
          ),
        ),
      ),
      SliverBox(
        SectionCard(
          title: l.holdingsTitle,
          children: [
            AsyncBody<List<HoldingDetail>>(
              value: holdings,
              onRetry: () => ref.invalidate(holdingsProvider),
              builder: (list) => list.isEmpty
                  ? EmptyState(icon: Icons.show_chart_rounded, title: l.holdingsNone, message: l.holdingsNoneHint)
                  : Column(
                      children: [
                        for (var i = 0; i < list.length; i++) ...[
                          if (i > 0) Divider(height: 1, color: context.tokens.hairline),
                          _HoldingRow(
                            h: list[i],
                            onTap: ref.watch(accessProvider).manage
                                ? () => _holdingActions(context, ref, list[i])
                                : null,
                          ),
                        ],
                      ],
                    ),
            ),
          ],
        ),
      ),
    ];
  }

  Future<void> _holdingActions(BuildContext context, WidgetRef ref, HoldingDetail h) async {
    final l = context.l10n;
    final choice = await showModalBottomSheet<String>(
      context: context,
      useRootNavigator: true,
      showDragHandle: true,
      builder: (ctx) => SafeArea(
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            ListTile(
              title: Text(h.securityName, style: ctx.text.titleMedium),
              subtitle: Text(h.isin, style: dataStyle(ctx, size: 12)),
            ),
            ListTile(
              leading: const Icon(Icons.edit_outlined),
              title: Text(l.edit),
              onTap: () => Navigator.pop(ctx, 'edit'),
            ),
            ListTile(
              leading: Icon(Icons.delete_outline_rounded, color: ctx.tokens.critical),
              title: Text(l.delete, style: TextStyle(color: ctx.tokens.critical)),
              onTap: () => Navigator.pop(ctx, 'delete'),
            ),
          ],
        ),
      ),
    );
    if (!context.mounted) return;
    if (choice == 'edit') return addHolding(context, ref, existing: h);
    if (choice == 'delete') {
      final ok = await confirmAction(
        context,
        title: l.holdingDeleteTitle(h.securityName),
        message: (h.source == 'manual' ? l.holdingDeleteManual : l.holdingDeleteImport)(
          Money.quantityMicros(h.quantityMicros, context.localeTag),
          Money.format(h.marketValueMinor, h.currency, context.localeTag),
        ),
        confirmLabel: l.delete,
        destructive: true,
      );
      if (!ok || !context.mounted) return;
      final ws = ref.read(activeWorkspaceProvider)!;
      final api = ref.read(apiProvider)!;
      final r = await runAdmin(
        context,
        ref,
        title: l.holdingDelete,
        subject: h.securityName,
        action: () async {
          await api.deleteHolding(ws.id, h.id);
          return true;
        },
      );
      if (r == true) {
        ref.invalidate(holdingsProvider);
        ref.invalidate(netWorthProvider);
      }
    }
  }
}

class _HoldingRow extends StatelessWidget {
  const _HoldingRow({required this.h, required this.onTap});
  final HoldingDetail h;
  final VoidCallback? onTap;

  @override
  Widget build(BuildContext context) {
    final loc = context.localeTag;
    final gainTone = h.unrealizedGainMinor >= 0 ? context.tokens.positive : context.tokens.critical;
    return InkWell(
      onTap: onTap,
      child: Padding(
        padding: const EdgeInsets.symmetric(vertical: 10),
        child: Row(
          children: [
            InitialBadge(InitialBadge.initialOf(h.securityName), tone: Tone.info),
            const SizedBox(width: 12),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(
                    h.securityName,
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: context.text.bodyMedium?.copyWith(fontWeight: FontWeight.w600),
                  ),
                  const SizedBox(height: 2),
                  Text(
                    '${Money.quantityMicros(h.quantityMicros, loc)} × ${h.ticker ?? h.isin}',
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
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
            Column(
              crossAxisAlignment: CrossAxisAlignment.end,
              children: [
                AmountText(h.marketValueMinor, h.currency, size: 15, weight: FontWeight.w700),
                Text(
                  Money.percentFromBasisPoints(h.unrealizedGainBps, loc, signed: true),
                  style: dataStyle(context, size: 12, weight: FontWeight.w500, color: gainTone),
                ),
              ],
            ),
            if (onTap != null)
              IconButton(
                tooltip: context.l10n.holdingActions,
                onPressed: onTap,
                icon: const Icon(Icons.more_horiz_rounded),
              ),
          ],
        ),
      ),
    );
  }
}

class _HoldingInput {
  _HoldingInput(
    this.name,
    this.isin,
    this.assetClass,
    this.quantityMicros,
    this.avgCostMinor,
    this.marketValueMinor,
    this.lastPriceMinor,
  );
  final String name;
  final String isin;
  final String assetClass;
  final int quantityMicros;
  final int avgCostMinor;
  final int marketValueMinor;
  final int lastPriceMinor;
}

class _HoldingForm extends StatefulWidget {
  const _HoldingForm({required this.scroll, this.existing});
  final ScrollController scroll;
  final HoldingDetail? existing;
  @override
  State<_HoldingForm> createState() => _HoldingFormState();
}

class _HoldingFormState extends State<_HoldingForm> {
  late final _name = TextEditingController(text: widget.existing?.securityName);
  late final _isin = TextEditingController(text: widget.existing?.isin);
  late final _qty = TextEditingController(
    text: widget.existing == null
        ? ''
        : Money.quantityMicros(widget.existing!.quantityMicros, 'de').replaceAll('.', ''),
  );
  late final _cost = TextEditingController(
    text: widget.existing == null ? '' : Money.toInput(widget.existing!.avgCostMinor),
  );
  late final _value = TextEditingController(
    text: widget.existing == null ? '' : Money.toInput(widget.existing!.marketValueMinor),
  );
  late String _class = widget.existing?.assetClass ?? 'etf';
  String? _error;

  @override
  Widget build(BuildContext context) {
    final l = context.l10n;
    final money = [FilteringTextInputFormatter.allow(RegExp(r'[0-9.,]'))];
    final editing = widget.existing != null;
    return ListView(
      controller: widget.scroll,
      padding: const EdgeInsets.fromLTRB(20, 0, 20, 24),
      children: [
        Text(editing ? l.holdingEdit : l.holdingAdd, style: context.text.titleLarge),
        const SizedBox(height: 16),
        TextField(
          controller: _name,
          enabled: !editing,
          decoration: InputDecoration(labelText: l.name),
        ),
        const SizedBox(height: 12),
        TextField(
          controller: _isin,
          enabled: !editing,
          textCapitalization: TextCapitalization.characters,
          style: dataStyle(context, size: 15),
          decoration: const InputDecoration(labelText: 'ISIN', hintText: 'IE00B4L5Y983'),
        ),
        const SizedBox(height: 12),
        if (!editing)
          DropdownButtonFormField<String>(
            initialValue: _class,
            decoration: InputDecoration(labelText: l.assetClass),
            items: [
              for (final c in const ['etf', 'stock', 'bond', 'fund', 'crypto', 'other'])
                DropdownMenuItem(value: c, child: Text(l.assetClassName(c))),
            ],
            onChanged: (v) => setState(() => _class = v ?? 'etf'),
          ),
        const SizedBox(height: 12),
        TextField(
          controller: _qty,
          keyboardType: const TextInputType.numberWithOptions(decimal: true),
          inputFormatters: money,
          style: dataStyle(context, size: 15),
          decoration: InputDecoration(labelText: l.quantity),
        ),
        const SizedBox(height: 12),
        TextField(
          controller: _cost,
          keyboardType: const TextInputType.numberWithOptions(decimal: true),
          inputFormatters: money,
          style: dataStyle(context, size: 15),
          decoration: InputDecoration(labelText: l.avgCost),
        ),
        const SizedBox(height: 12),
        TextField(
          controller: _value,
          keyboardType: const TextInputType.numberWithOptions(decimal: true),
          inputFormatters: money,
          style: dataStyle(context, size: 15),
          decoration: InputDecoration(labelText: l.marketValue),
        ),
        if (_error != null)
          Padding(
            padding: const EdgeInsets.only(top: 8),
            child: Text(_error!, style: TextStyle(color: context.tokens.critical)),
          ),
        const SizedBox(height: 18),
        FilledButton(
          onPressed: () {
            final q = Money.parseMicros(_qty.text);
            final cost = Money.parse(_cost.text) ?? 0;
            final value = Money.parse(_value.text) ?? 0;
            if (_name.text.trim().isEmpty || _isin.text.trim().length < 12 || q == null || q <= 0) {
              setState(() => _error = l.holdingInvalid);
              return;
            }
            final price = q == 0 ? 0 : (value * 1000000) ~/ q;
            Navigator.pop(
              context,
              _HoldingInput(_name.text.trim(), _isin.text.trim().toUpperCase(), _class, q, cost, value, price),
            );
          },
          child: Text(l.save),
        ),
      ],
    );
  }
}

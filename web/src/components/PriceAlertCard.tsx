import { useNavigate } from 'react-router-dom';
import { TrendingUp } from 'lucide-react';
import { useI18n } from '../i18n/context';
import type { PriceIncreaseAlert } from '../lib/api';
import { formatBpsPercent, formatDate, formatMinor } from '../lib/money';
import { ActionMenu, Button } from './ui';

/**
 * One price-increase alert. A price increase is a warning (amber), not an error, and offers
 * the same actions everywhere: notice period, ignore, and a menu.
 */
export function PriceAlertCard({
  alert,
  onOpenContract,
  onIgnore,
  compact = false,
}: {
  alert: PriceIncreaseAlert;
  onOpenContract?: () => void;
  onIgnore: () => void;
  compact?: boolean;
}) {
  const { locale, t } = useI18n();
  const navigate = useNavigate();
  const open = onOpenContract ?? (() => navigate(`/contracts${alert.contract_id ? `?open=${alert.contract_id}` : ''}`));
  return (
    <div className="flex flex-col gap-2 rounded-xl border border-status-warning/40 bg-status-warning/10 p-3.5">
      <div className="flex items-start gap-2.5">
        <TrendingUp className="mt-0.5 h-4 w-4 shrink-0 status-warning" aria-hidden />
        <div className="min-w-0 flex-1">
          <div className="truncate text-sm font-semibold">{alert.provider_name}</div>
          <div className="text-xs text-muted-foreground">
            {t.contracts.increaseSince.replace('{date}', formatDate(alert.detected_at, locale))}
          </div>
        </div>
        <span className="shrink-0 rounded-full border border-status-warning/50 px-2 py-0.5 font-data text-[11px] font-semibold status-warning">
          {formatBpsPercent(alert.increase_bps, locale)}
        </span>
      </div>
      <div className="flex items-baseline gap-2 font-data">
        <s className="text-xs text-muted-foreground">{formatMinor(alert.previous_amount_minor, alert.currency, locale)}</s>
        <span className="text-base font-bold">{formatMinor(alert.current_amount_minor, alert.currency, locale)}</span>
        <span className="font-sans text-xs text-muted-foreground">{t.contracts.perMonth}</span>
      </div>
      <div className="flex flex-nowrap items-center gap-1.5">
        {!compact && alert.contract_id && (
          <Button
            size="sm"
            variant="outline"
            onClick={open}
            className="shrink-0 border-status-warning/60 bg-status-warning/15 status-warning hover:bg-status-warning/25"
          >
            {t.contracts.viewNotice}
          </Button>
        )}
        <Button size="sm" variant="ghost" onClick={onIgnore} className="shrink-0">
          {t.contracts.ignore}
        </Button>
        <span className="ml-auto">
          <ActionMenu
            label={t.contracts.alertActions}
            items={[
              ...(alert.contract_id ? [{ label: t.contracts.openContract, onClick: open }] : []),
              ...(alert.contract_id
                ? [{ label: t.contracts.showBookings, onClick: () => navigate(`/transactions?contract_id=${alert.contract_id}`) }]
                : []),
              { label: t.contracts.ignore, onClick: onIgnore },
            ]}
          />
        </span>
      </div>
    </div>
  );
}

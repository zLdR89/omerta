import { useState } from 'react';
import { ArrowDown, ArrowUp, Eye, EyeOff, GripVertical } from 'lucide-react';
import { useI18n } from '../i18n/context';
import {
  DEFAULT_DASH_LAYOUT,
  moveCard,
  moveSection,
  toggleCard,
  toggleSection,
  type DashCardId,
  type DashLayout,
  type DashSectionId,
} from '../lib/dashboardLayout';
import { Button, Modal, cn } from './ui';

function Row({
  name,
  hidden,
  first,
  last,
  onUp,
  onDown,
  onToggle,
  drag,
}: {
  name: string;
  hidden: boolean;
  first: boolean;
  last: boolean;
  onUp: () => void;
  onDown: () => void;
  onToggle: () => void;
  drag?: { onStart: () => void; onOver: () => void; onEnd: () => void; active: boolean };
}) {
  const { t } = useI18n();
  return (
    <li
      draggable={Boolean(drag)}
      onDragStart={drag ? (e) => {
        e.dataTransfer.effectAllowed = 'move';
        drag.onStart();
      } : undefined}
      onDragOver={drag ? (e) => {
        e.preventDefault();
        drag.onOver();
      } : undefined}
      onDragEnd={drag?.onEnd}
      onDrop={drag ? (e) => e.preventDefault() : undefined}
      className={cn(
        'flex items-center gap-2 rounded-md border border-border px-3 py-2',
        hidden && 'opacity-60',
        drag?.active && 'border-primary/60 bg-primary/10'
      )}
    >
      {drag && <GripVertical className="h-4 w-4 shrink-0 cursor-grab text-muted-foreground" aria-hidden />}
      <span className="flex-1 text-sm font-medium">{name}</span>
      <Button variant="ghost" size="sm" className="h-8 w-8 px-0" aria-label={`${name}: ${t.accounts.moveUp}`} disabled={first} onClick={onUp}>
        <ArrowUp className="h-4 w-4" />
      </Button>
      <Button variant="ghost" size="sm" className="h-8 w-8 px-0" aria-label={`${name}: ${t.accounts.moveDown}`} disabled={last} onClick={onDown}>
        <ArrowDown className="h-4 w-4" />
      </Button>
      <Button variant="ghost" size="sm" className="h-8 w-8 px-0" aria-pressed={!hidden} aria-label={`${name}: ${hidden ? t.accounts.unhide : t.accounts.hide}`} onClick={onToggle}>
        {hidden ? <EyeOff className="h-4 w-4" /> : <Eye className="h-4 w-4" />}
      </Button>
    </li>
  );
}

/** Lets the user order and hide overview cards and sections (stored in the user's preferences). */
export function CustomizeDashboard({
  open,
  onClose,
  layout,
  onChange,
}: {
  open: boolean;
  onClose: () => void;
  layout: DashLayout;
  onChange: (l: DashLayout) => void;
}) {
  const { t } = useI18n();
  const [dragCard, setDragCard] = useState<DashCardId | null>(null);
  const sectionNames: Record<DashSectionId, string> = {
    alerts: t.dashboard.sectionAlerts,
    kpis: t.dashboard.sectionKpis,
    wealth: t.dashboard.sectionWealth,
    accounts: t.dashboard.accountsTitle,
    upcoming: t.dashboard.upcomingObligations,
    recent: t.dashboard.recentTransactions,
  };
  const cardNames: Record<DashCardId, string> = {
    free: t.dashboard.freeToSpend,
    month: t.dashboard.monthBalance.replace('{month}', '').trim(),
    wealth: t.dashboard.wealth,
    emergency: t.dashboard.emergencyFund,
    contracts: t.dashboard.activeContracts,
  };
  return (
    <Modal open={open} title={t.dashboard.customize} onClose={onClose} maxWidth="max-w-md">
      <p className="mb-3 text-xs text-muted-foreground">{t.dashboard.customizeHint}</p>
      <h3 className="mb-1.5 text-xs font-semibold uppercase tracking-wider text-muted-foreground">
        {t.dashboard.cardsTitle} <span className="normal-case tracking-normal font-normal">· {t.dashboard.dragHint}</span>
      </h3>
      <ul className="space-y-1.5">
        {layout.cards.map((id, i) => (
          <Row
            key={id}
            name={cardNames[id]}
            hidden={layout.hiddenCards.includes(id)}
            first={i === 0}
            last={i === layout.cards.length - 1}
            onUp={() => onChange(moveCard(layout, id, i - 1))}
            onDown={() => onChange(moveCard(layout, id, i + 1))}
            onToggle={() => onChange(toggleCard(layout, id))}
            drag={{
              active: dragCard === id,
              onStart: () => setDragCard(id),
              onOver: () => {
                if (dragCard && dragCard !== id) onChange(moveCard(layout, dragCard, i));
              },
              onEnd: () => setDragCard(null),
            }}
          />
        ))}
      </ul>
      <h3 className="mb-1.5 mt-4 text-xs font-semibold uppercase tracking-wider text-muted-foreground">{t.dashboard.sectionsTitle}</h3>
      <ul className="space-y-1.5">
        {layout.order.map((id, i) => (
          <Row
            key={id}
            name={sectionNames[id]}
            hidden={layout.hidden.includes(id)}
            first={i === 0}
            last={i === layout.order.length - 1}
            onUp={() => onChange(moveSection(layout, id, -1))}
            onDown={() => onChange(moveSection(layout, id, 1))}
            onToggle={() => onChange(toggleSection(layout, id))}
          />
        ))}
      </ul>
      <div className="mt-4 flex justify-between">
        <Button variant="ghost" onClick={() => onChange(DEFAULT_DASH_LAYOUT)}>
          {t.dashboard.resetLayout}
        </Button>
        <Button onClick={onClose}>{t.app.close}</Button>
      </div>
    </Modal>
  );
}

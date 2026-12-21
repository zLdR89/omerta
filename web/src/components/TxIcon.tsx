import { useState } from 'react';
import {
  ArrowDownLeft,
  ArrowLeftRight,
  Banknote,
  Car,
  Circle,
  CreditCard,
  FileText,
  Heart,
  Home,
  Landmark,
  Repeat,
  Send,
  Shield,
  ShoppingBag,
  ShoppingCart,
  Utensils,
  Wifi,
  Zap,
  type LucideIcon,
} from 'lucide-react';
import type { Category, Transaction } from '../lib/api';
import { txVisual, type IconKey } from '../lib/txVisual';
import { cn } from './ui';

const ICONS: Record<IconKey, LucideIcon> = {
  banknote: Banknote,
  home: Home,
  zap: Zap,
  'shopping-cart': ShoppingCart,
  utensils: Utensils,
  car: Car,
  repeat: Repeat,
  shield: Shield,
  wifi: Wifi,
  heart: Heart,
  bag: ShoppingBag,
  landmark: Landmark,
  'arrow-left-right': ArrowLeftRight,
  'credit-card': CreditCard,
  'file-text': FileText,
  send: Send,
  'arrow-down-left': ArrowDownLeft,
  circle: Circle,
};

/** Round icon for a booking: the merchant's logo if Omerta knows it, else the category icon
 * in the category colour, else the kind of booking. */
export function TxIcon({
  tx,
  category,
  size = 'md',
}: {
  tx: Pick<Transaction, 'amount_minor' | 'is_internal_transfer' | 'remittance_info' | 'counterparty_name' | 'merchant_logo'>;
  category?: Pick<Category, 'name' | 'icon' | 'color'>;
  size?: 'sm' | 'md';
}) {
  const [logoFailed, setLogoFailed] = useState(false);
  const v = txVisual(tx, category);
  const Icon = ICONS[v.icon];
  const logo = tx.merchant_logo ?? '';
  if (!tx.is_internal_transfer && logo.startsWith('/api/v1/merchant-logos/') && !logoFailed) {
    return (
      <span
        aria-hidden="true"
        className={cn(
          'inline-flex shrink-0 items-center justify-center overflow-hidden rounded-full bg-white ring-1 ring-border',
          size === 'sm' ? 'h-7 w-7' : 'h-9 w-9'
        )}
      >
        <img
          src={logo}
          alt=""
          loading="lazy"
          className={logo.endsWith('.svg') ? (size === 'sm' ? 'h-3.5 w-3.5' : 'h-[18px] w-[18px]') : 'h-full w-full object-cover'}
          onError={() => setLogoFailed(true)}
        />
      </span>
    );
  }
  return (
    <span
      aria-hidden="true"
      className={cn(
        'inline-flex shrink-0 items-center justify-center rounded-full',
        size === 'sm' ? 'h-7 w-7' : 'h-9 w-9',
        !v.color && (v.kind === 'income' ? 'bg-status-positive/15 status-positive' : 'bg-muted text-muted-foreground')
      )}
      style={v.color ? { backgroundColor: `${v.color}26`, color: v.color } : undefined}
    >
      <Icon className={size === 'sm' ? 'h-3.5 w-3.5' : 'h-4 w-4'} />
    </span>
  );
}

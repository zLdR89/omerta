import { Link } from 'react-router-dom';
import React, { useEffect, useRef, useState } from 'react';
import { Briefcase, ChevronDown, Home, Info, User, Users, X } from 'lucide-react';
import type { WorkspaceKind } from '../lib/api';

export function cn(...parts: Array<string | false | null | undefined>): string {
  return parts.filter(Boolean).join(' ');
}

export interface GlassPanelProps extends React.HTMLAttributes<HTMLDivElement> {
  variant?: 'default' | 'compact' | 'highlight' | 'featured';
}

export function GlassPanel({ variant = 'default', className, children, ...rest }: GlassPanelProps) {
  return (
    <div
      className={cn(
        'min-w-0 rounded-lg border border-border bg-card text-card-foreground elevation-1 dark:glass-surface',
        variant === 'default' && 'p-5',
        variant === 'compact' && 'p-3.5',
        variant === 'highlight' && 'p-5 border-l-[3px] border-l-primary',
        variant === 'featured' && 'p-5 glass-panel-featured',
        className
      )}
      {...rest}
    >
      {children}
    </div>
  );
}

export interface ButtonProps extends React.ButtonHTMLAttributes<HTMLButtonElement> {
  variant?: 'primary' | 'secondary' | 'outline' | 'ghost' | 'destructive';
  size?: 'sm' | 'md' | 'lg';
  shine?: boolean;
}

export function Button({
  variant = 'primary',
  size = 'md',
  shine = false,
  className,
  children,
  type = 'button',
  ...rest
}: ButtonProps) {
  return (
    <button
      type={type}
      className={cn(
        'inline-flex items-center justify-center gap-2 rounded-md font-medium transition-colors disabled:opacity-50 disabled:pointer-events-none',
        size === 'sm' && 'h-8 px-3 text-xs',
        size === 'md' && 'h-9 px-4 text-sm',
        size === 'lg' && 'h-11 px-5 text-sm',
        variant === 'primary' && 'bg-primary text-primary-foreground hover:opacity-90',
        variant === 'secondary' && 'bg-secondary text-secondary-foreground hover:opacity-90',
        variant === 'outline' && 'border border-border bg-transparent text-foreground hover:bg-muted',
        variant === 'ghost' && 'bg-transparent text-foreground hover:bg-muted',
        variant === 'destructive' && 'bg-destructive text-destructive-foreground hover:opacity-90',
        shine && 'btn-shine btn-glow',
        className
      )}
      {...rest}
    >
      {children}
    </button>
  );
}

export type PillTone = 'positive' | 'warning' | 'critical' | 'info' | 'neutral' | 'primary';

export function StatusPill({
  tone = 'neutral',
  className,
  children,
}: {
  tone?: PillTone;
  className?: string;
  children: React.ReactNode;
}) {
  const toneStyle: Record<PillTone, string> = {
    positive: 'bg-status-positive/15 text-status-positive border-status-positive/30',
    warning: 'bg-status-warning/15 text-status-warning border-status-warning/30',
    critical: 'bg-status-critical/15 text-status-critical border-status-critical/30',
    info: 'bg-status-info/15 text-status-info border-status-info/30',
    primary: 'bg-primary/15 text-primary border-primary/30',
    neutral: 'bg-muted text-muted-foreground border-border',
  };
  return (
    <span
      className={cn(
        'inline-flex items-center gap-1 rounded-full border px-2.5 py-0.5 text-xs font-semibold whitespace-nowrap',
        toneStyle[tone],
        className
      )}
    >
      {children}
    </span>
  );
}

export function StatCard({
  label,
  value,
  subtext,
  icon,
  infoTip,
  tone = 'default',
  featured = false,
  to,
}: {
  label: string;
  value: React.ReactNode;
  subtext?: React.ReactNode;
  icon: React.ReactNode;
  infoTip?: string;
  tone?: 'default' | 'positive' | 'warning' | 'critical';
  featured?: boolean;
  /** Where the number comes from; the whole card links there. */
  to?: string;
}) {
  const card = (
    <GlassPanel
      variant={featured ? 'featured' : 'default'}
      className={cn('flex h-full flex-col gap-2', to && 'transition-colors group-hover:border-primary/50')}
    >
      <div className="flex items-center justify-between gap-2">
        <span className="inline-flex items-center gap-1.5 text-xs font-semibold uppercase tracking-wider text-muted-foreground">
          <span>{label}</span>
          {infoTip && <InfoTip text={infoTip} />}
        </span>
        <span className="flex h-8 w-8 items-center justify-center rounded-md bg-muted text-primary">{icon}</span>
      </div>
      <div
        className={cn(
          'font-data text-2xl font-bold tracking-tight',
          tone === 'positive' && 'status-positive',
          tone === 'warning' && 'status-warning',
          tone === 'critical' && 'status-critical'
        )}
      >
        {value}
      </div>
      {subtext && <div className="text-xs text-muted-foreground">{subtext}</div>}
    </GlassPanel>
  );
  if (!to) return card;
  return (
    <Link
      to={to}
      className="group block rounded-xl focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
    >
      {card}
    </Link>
  );
}

export function ProgressMeter({
  percent,
  tone = 'secondary',
  className,
}: {
  percent: number;
  tone?: 'primary' | 'secondary' | 'positive' | 'warning' | 'critical';
  className?: string;
}) {
  const clamped = Math.max(0, Math.min(100, Math.round(percent)));
  const fillClass =
    tone === 'primary'
      ? 'bg-primary'
      : tone === 'positive'
        ? 'bg-status-positive'
        : tone === 'warning'
          ? 'bg-status-warning'
          : tone === 'critical'
            ? 'bg-status-critical'
            : 'bg-secondary';

  return (
    <div className={cn('h-2 w-full overflow-hidden rounded-full bg-muted', className)}>
      <div
        className={cn('h-full rounded-full transition-all duration-300', fillClass)}
        style={{ width: `${clamped}%` }}
      />
    </div>
  );
}

export function Input({ className, ...props }: React.InputHTMLAttributes<HTMLInputElement>) {
  return (
    <input
      className={cn(
        'h-9 w-full rounded-md border border-input bg-background px-3 text-sm text-foreground placeholder:text-muted-foreground/70 focus:border-ring focus:outline-none disabled:opacity-50',
        className
      )}
      {...props}
    />
  );
}

export function Textarea({ className, ...props }: React.TextareaHTMLAttributes<HTMLTextAreaElement>) {
  return (
    <textarea
      className={cn(
        'w-full rounded-md border border-input bg-background p-3 text-sm text-foreground placeholder:text-muted-foreground/70 focus:border-ring focus:outline-none disabled:opacity-50',
        className
      )}
      {...props}
    />
  );
}

/**
 * Brandkit-styled Select with consistent custom ChevronDown icon, appearance-none,
 * generous right padding, and crisp Dark/Light option contrast.
 */
export function Select({
  className,
  wrapperClassName,
  children,
  ...props
}: React.SelectHTMLAttributes<HTMLSelectElement> & { wrapperClassName?: string }) {
  const isFullWidth = className?.includes('w-full');
  return (
    <div className={cn('relative inline-flex items-center', isFullWidth && 'w-full', wrapperClassName)}>
      <select
        className={cn(
          'h-9 appearance-none rounded-md border border-input bg-card pl-3 pr-8 text-sm text-foreground transition-colors focus:border-ring focus:outline-none disabled:opacity-50 [&>option]:bg-card [&>option]:text-foreground',
          className
        )}
        {...props}
      >
        {children}
      </select>
      <ChevronDown
        aria-hidden="true"
        className="pointer-events-none absolute right-2.5 h-4 w-4 text-muted-foreground"
      />
    </div>
  );
}

/**
 * Accessible Info Icon with Popover explanation (click/tap for mobile PWA + Escape/outside dismiss).
 */
export function InfoTip({
  text,
  title,
  align = 'left',
}: {
  text: string;
  title?: string;
  align?: 'left' | 'right';
}) {
  const [open, setOpen] = useState(false);
  const ref = useRef<HTMLSpanElement>(null);

  useEffect(() => {
    if (!open) return;
    function handleOutside(e: MouseEvent) {
      if (ref.current && !ref.current.contains(e.target as Node)) {
        setOpen(false);
      }
    }
    function handleKey(e: KeyboardEvent) {
      if (e.key === 'Escape') setOpen(false);
    }
    document.addEventListener('mousedown', handleOutside);
    document.addEventListener('keydown', handleKey);
    return () => {
      document.removeEventListener('mousedown', handleOutside);
      document.removeEventListener('keydown', handleKey);
    };
  }, [open]);

  return (
    <span ref={ref} className="relative inline-flex items-center align-middle">
      <button
        type="button"
        onClick={(e) => {
          e.stopPropagation();
          setOpen((v) => !v);
        }}
        aria-expanded={open}
        aria-label={title || 'Info'}
        className="inline-flex h-5 w-5 items-center justify-center rounded-full text-muted-foreground hover:bg-muted hover:text-primary transition-colors"
      >
        <Info className="h-3.5 w-3.5" />
      </button>
      {open && (
        <div
          role="dialog"
          className={cn(
            'absolute top-full z-50 mt-2 w-72 max-w-[85vw] rounded-lg border border-border bg-popover p-3 text-left text-xs font-normal normal-case tracking-normal text-popover-foreground elevation-2',
            align === 'right' ? 'right-0' : 'left-0'
          )}
        >
          {title && <div className="mb-1 font-semibold text-foreground">{title}</div>}
          <p className="leading-relaxed text-muted-foreground">{text}</p>
        </div>
      )}
    </span>
  );
}

export interface ActionMenuItem {
  label: string;
  icon?: React.ReactNode;
  onClick: () => void;
  disabled?: boolean;
  destructive?: boolean;
}

/**
 * Uniform overflow action menu (⋯) for table rows and cards.
 */
export function ActionMenu({ items, label = 'Actions' }: { items: ActionMenuItem[]; label?: string }) {
  const [open, setOpen] = useState(false);
  const ref = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!open) return;
    function handleOutside(e: MouseEvent) {
      if (ref.current && !ref.current.contains(e.target as Node)) {
        setOpen(false);
      }
    }
    function handleKey(e: KeyboardEvent) {
      if (e.key === 'Escape') setOpen(false);
    }
    document.addEventListener('mousedown', handleOutside);
    document.addEventListener('keydown', handleKey);
    return () => {
      document.removeEventListener('mousedown', handleOutside);
      document.removeEventListener('keydown', handleKey);
    };
  }, [open]);

  return (
    <div ref={ref} className="relative inline-block text-left">
      <Button
        variant="ghost"
        size="sm"
        aria-label={label}
        aria-expanded={open}
        onClick={() => setOpen((v) => !v)}
        className="h-9 w-9 min-w-[36px] px-0 text-foreground"
      >
        <svg viewBox="0 0 24 24" className="h-5 w-5" fill="currentColor" aria-hidden="true">
          <circle cx="5" cy="12" r="2.5" />
          <circle cx="12" cy="12" r="2.5" />
          <circle cx="19" cy="12" r="2.5" />
        </svg>
      </Button>
      {open && (
        <div
          role="menu"
          className="absolute right-0 top-full z-40 mt-1 w-52 rounded-lg border border-border bg-popover p-1 text-popover-foreground elevation-2"
        >
          {items.map((item, idx) => (
            <button
              key={idx}
              type="button"
              role="menuitem"
              disabled={item.disabled}
              onClick={() => {
                setOpen(false);
                item.onClick();
              }}
              className={cn(
                'flex w-full items-center gap-2 rounded-md px-2.5 py-2 text-left text-xs font-medium transition-colors hover:bg-muted disabled:opacity-50',
                item.destructive ? 'status-critical' : 'text-foreground'
              )}
            >
              {item.icon && <span className="shrink-0">{item.icon}</span>}
              <span className="truncate">{item.label}</span>
            </button>
          ))}
        </div>
      )}
    </div>
  );
}

export function Modal({
  open,
  title,
  onClose,
  children,
  maxWidth = 'max-w-lg',
}: {
  open: boolean;
  title: string;
  onClose: () => void;
  children: React.ReactNode;
  maxWidth?: string;
}) {
  if (!open) return null;
  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-background/80 p-4 backdrop-blur-sm"
      role="dialog"
      aria-modal="true"
      aria-label={title}
    >
      <div
        className={cn(
          'w-full rounded-lg border border-border bg-card p-6 text-card-foreground elevation-2 max-h-[90vh] overflow-y-auto',
          maxWidth
        )}
      >
        <div className="mb-4 flex items-center justify-between gap-4">
          <h2 className="text-lg font-bold tracking-tight">{title}</h2>
          <Button variant="ghost" size="sm" onClick={onClose} aria-label="Close">
            <X className="h-4 w-4" />
          </Button>
        </div>
        {children}
      </div>
    </div>
  );
}

export function WorkspaceKindBadge({ kind, label }: { kind: WorkspaceKind; label: string }) {
  const Icon = kind === 'business' ? Briefcase : kind === 'household' ? Home : User;
  const tone: PillTone = kind === 'business' ? 'info' : kind === 'household' ? 'positive' : 'primary';
  return (
    <StatusPill tone={tone}>
      <Icon className="h-3 w-3" />
      <span>{label}</span>
    </StatusPill>
  );
}

/** Compact label for a person badge: explicit shortName if set, otherwise initials (e.g. "Alex" -> "A", "Hans Otto" -> "HO", "Sam-Lee" -> "SL"). */
export function personShortLabel(name: string, shortName?: string): string {
  const custom = (shortName || '').trim();
  if (custom) return custom;
  const parts = name
    .trim()
    .split(/[\s-]+/)
    .filter(Boolean);
  if (parts.length >= 2) {
    return (parts[0][0] + parts[1][0]).toUpperCase();
  }
  if (parts.length === 1) {
    return parts[0][0].toUpperCase();
  }
  return '?';
}

export function PersonBadge({
  name,
  shortName,
  isShared,
  compact = false,
}: {
  name: string;
  shortName?: string;
  isShared?: boolean;
  compact?: boolean;
}) {
  const label = compact ? personShortLabel(name, shortName) : name;
  return (
    <StatusPill tone={isShared ? 'info' : 'neutral'}>
      {isShared ? <Users className="h-3 w-3" /> : <User className="h-3 w-3" />}
      <span title={compact ? name : undefined}>{label}</span>
    </StatusPill>
  );
}

export function EmptyState({
  icon,
  title,
  description,
  action,
}: {
  icon: React.ReactNode;
  title: string;
  description?: string;
  action?: React.ReactNode;
}) {
  return (
    <GlassPanel className="flex flex-col items-center justify-center py-12 text-center">
      <div className="mb-3 flex h-12 w-12 items-center justify-center rounded-xl bg-muted text-primary">{icon}</div>
      <h3 className="text-base font-semibold">{title}</h3>
      {description && <p className="mt-1 max-w-md text-sm text-muted-foreground">{description}</p>}
      {action && <div className="mt-4">{action}</div>}
    </GlassPanel>
  );
}

export function SkeletonRows({ count = 4 }: { count?: number }) {
  return (
    <div className="space-y-3">
      {Array.from({ length: count }).map((_, i) => (
        <div key={i} className="h-12 w-full rounded-md skeleton-shimmer" />
      ))}
    </div>
  );
}

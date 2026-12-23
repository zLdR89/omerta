import { Briefcase, Home, Share2, User } from 'lucide-react';
import type { WorkspaceKind } from '../lib/api';
import { cn } from './ui';

const LOOK = {
  share: { Icon: Share2, tone: 'bg-secondary/20 text-secondary' },
  business: { Icon: Briefcase, tone: 'bg-status-positive/20 status-positive' },
  household: { Icon: Home, tone: 'bg-status-info/20 status-info' },
  personal: { Icon: User, tone: 'bg-primary/20 text-primary' },
};

/** The mark of a workspace or share: colour and icon by its kind. */
export function SourceMark({ kind, size = 'md' }: { kind: WorkspaceKind | 'share'; size?: 'xs' | 'sm' | 'md' }) {
  const { Icon, tone } = LOOK[kind] ?? LOOK.personal;
  return (
    <span
      aria-hidden="true"
      className={cn(
        'inline-flex shrink-0 items-center justify-center',
        size === 'xs' ? 'h-4 w-4 rounded' : size === 'sm' ? 'h-8 w-8 rounded-lg' : 'h-10 w-10 rounded-lg',
        tone
      )}
    >
      <Icon className={size === 'xs' ? 'h-2.5 w-2.5' : size === 'sm' ? 'h-4 w-4' : 'h-5 w-5'} />
    </span>
  );
}

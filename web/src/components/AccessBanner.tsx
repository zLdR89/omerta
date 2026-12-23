import { Eye, Share2 } from 'lucide-react';
import { useAccess } from '../lib/access';
import { useI18n } from '../i18n/context';

/** Says why editing is missing: a viewer, or accounts someone else shares. */
export function AccessBanner() {
  const { share, readOnly } = useAccess();
  const { t } = useI18n();
  if (!share && !readOnly) return null;
  const text = !share ? t.sharing.bannerViewer : readOnly ? t.sharing.bannerShareView : t.sharing.bannerShareEdit;
  const Icon = share ? Share2 : Eye;
  return (
    <div role="note" className="flex items-center gap-2.5 rounded-md border border-status-info/40 bg-status-info/10 px-3 py-2 text-sm">
      <Icon className="h-4 w-4 shrink-0 status-info" />
      <span>{text.replace('{name}', share?.shared_by ?? '')}</span>
    </div>
  );
}

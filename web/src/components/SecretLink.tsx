import { useState } from 'react';
import { Check, Copy, MailCheck, MailX, Share2 } from 'lucide-react';
import type { InviteOffer } from '../lib/api';
import { useI18n } from '../i18n/context';
import { formatDate } from '../lib/money';
import { QRCode } from './QRCode';
import { Button, Input } from './ui';

/**
 * An invite or reset link, shown exactly once: QR code, link, copy and the system's share
 * sheet where the browser has one. `email` is the address it was meant to be mailed to.
 */
export function SecretLink({ offer, email, hint }: { offer: InviteOffer; email?: string; hint: string }) {
  const { t, locale } = useI18n();
  const ts = t.sharing.link;
  const [copied, setCopied] = useState(false);
  const url = window.location.origin + offer.path;

  async function copy() {
    try {
      await navigator.clipboard.writeText(url);
      setCopied(true);
      window.setTimeout(() => setCopied(false), 2000);
    } catch {
      /* no clipboard access (plain http): the link stays selectable */
    }
  }

  return (
    <div className="space-y-4">
      {email && (
        <p className={`flex items-center gap-2 text-sm ${offer.mail_sent ? 'status-positive' : 'status-warning'}`}>
          {offer.mail_sent ? <MailCheck className="h-4 w-4 shrink-0" /> : <MailX className="h-4 w-4 shrink-0" />}
          <span>{(offer.mail_sent ? ts.mailSent : ts.mailFailed).replace('{email}', email)}</span>
        </p>
      )}
      <div className="flex justify-center">
        <QRCode value={url} label={ts.qrLabel} />
      </div>
      <div className="flex gap-2">
        <Input readOnly value={url} aria-label={ts.linkLabel} onFocus={(e) => e.target.select()} className="font-data text-xs" />
        <Button variant="outline" onClick={() => void copy()} className="shrink-0">
          {copied ? <Check className="h-4 w-4 status-positive" /> : <Copy className="h-4 w-4" />}
          <span>{copied ? t.app.copied : t.app.copy}</span>
        </Button>
        {typeof navigator.share === 'function' && (
          <Button variant="outline" onClick={() => void navigator.share({ url }).catch(() => undefined)} aria-label={ts.share}>
            <Share2 className="h-4 w-4" />
          </Button>
        )}
      </div>
      <p className="text-xs text-muted-foreground">
        {hint} {ts.once.replace('{date}', formatDate(offer.invite.expires_at, locale))}
      </p>
    </div>
  );
}

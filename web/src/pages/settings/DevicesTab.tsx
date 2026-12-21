import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { Check, Fingerprint, Pencil, ShieldCheck, Smartphone, Trash2, X } from 'lucide-react';
import qrcode from 'qrcode-generator';
import { api, type AuditEvent, type Device, type DevicePairingOffer } from '../../lib/api';
import { useI18n } from '../../i18n/context';
import { Button, EmptyState, GlassPanel, Input, StatusPill } from '../../components/ui';

// Deep link scanned by the mobile app: the server URL plus the single-use pairing secret.
export function pairingDeepLink(origin: string, secret: string): string {
  return `omerta://pair?url=${encodeURIComponent(origin)}&secret=${encodeURIComponent(secret)}`;
}

function QRCode({ value, label }: { value: string; label: string }) {
  const { size, path } = useMemo(() => {
    const qr = qrcode(0, 'M');
    qr.addData(value);
    qr.make();
    const n = qr.getModuleCount();
    let d = '';
    for (let r = 0; r < n; r++) {
      for (let c = 0; c < n; c++) {
        if (qr.isDark(r, c)) d += `M${c + 4},${r + 4}h1v1h-1z`;
      }
    }
    return { size: n + 8, path: d };
  }, [value]);
  // Always dark-on-white with a quiet zone so phone cameras read it in both themes.
  return (
    <svg
      role="img"
      aria-label={label}
      viewBox={`0 0 ${size} ${size}`}
      className="h-56 w-56 rounded-md bg-white"
      shapeRendering="crispEdges"
    >
      <path d={path} fill="#0b0d10" />
    </svg>
  );
}

function useCountdown(expiresAt?: string): number {
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    if (!expiresAt) return;
    const id = window.setInterval(() => setNow(Date.now()), 1000);
    return () => window.clearInterval(id);
  }, [expiresAt]);
  if (!expiresAt) return 0;
  return Math.max(0, Math.round((new Date(expiresAt).getTime() - now) / 1000));
}

function formatDateTime(iso: string | undefined, locale: string, never: string): string {
  if (!iso) return never;
  return new Date(iso).toLocaleString(locale === 'de' ? 'de-DE' : 'en-GB', {
    dateStyle: 'medium',
    timeStyle: 'short',
  });
}

export function DevicesTab() {
  const { t, locale } = useI18n();
  const td = t.settings.devices;

  const [devices, setDevices] = useState<Device[]>([]);
  const [events, setEvents] = useState<AuditEvent[]>([]);
  const [offer, setOffer] = useState<DevicePairingOffer | null>(null);
  const [pairedName, setPairedName] = useState('');
  const [editing, setEditing] = useState<{ id: string; name: string } | null>(null);
  const [error, setError] = useState('');
  const remaining = useCountdown(offer?.expires_at);

  const reload = useCallback(async () => {
    try {
      const [d, a] = await Promise.all([api.listDevices(), api.listAuditEvents(50)]);
      setDevices(d.devices);
      setEvents(a.events);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to load devices');
    }
  }, []);

  useEffect(() => {
    void reload();
  }, [reload]);

  // Poll the pending offer until the app redeems it or it expires.
  useEffect(() => {
    if (!offer || remaining <= 0) return;
    const id = window.setInterval(async () => {
      try {
        const st = await api.getDevicePairing(offer.id);
        if (st.status === 'paired') {
          setPairedName(st.device?.name ?? '');
          setOffer(null);
          void reload();
        }
      } catch {
        /* transient; keep polling */
      }
    }, 2000);
    return () => window.clearInterval(id);
  }, [offer, remaining, reload]);

  async function startPairing() {
    setError('');
    setPairedName('');
    try {
      setOffer(await api.createDevicePairing());
      void reload();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to create pairing');
    }
  }

  async function saveRename(e: React.FormEvent) {
    e.preventDefault();
    if (!editing || !editing.name.trim()) return;
    try {
      await api.renameDevice(editing.id, editing.name.trim());
      setEditing(null);
      await reload();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to rename device');
    }
  }

  async function revoke(device: Device) {
    if (!window.confirm(td.revokeConfirm.replace('{name}', device.name))) return;
    try {
      await api.revokeDevice(device.id);
      await reload();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to revoke device');
    }
  }

  const mm = String(Math.floor(remaining / 60)).padStart(1, '0');
  const ss = String(remaining % 60).padStart(2, '0');

  return (
    <div className="space-y-6">
      {error && (
        <div className="rounded-md border border-status-critical/40 bg-status-critical/10 px-4 py-2.5 text-sm status-critical">
          {error}
        </div>
      )}

      <GlassPanel className="space-y-4">
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div className="flex items-center gap-2">
            <Smartphone className="h-4 w-4 text-primary" />
            <div>
              <h2 className="text-base font-bold">{td.pairTitle}</h2>
              <p className="text-xs text-muted-foreground">{td.pairSubtitle}</p>
            </div>
          </div>
          <Button size="sm" onClick={() => void startPairing()}>
            <Smartphone className="h-3.5 w-3.5" />
            <span>{td.pairButton}</span>
          </Button>
        </div>

        {pairedName && (
          <div className="flex items-center gap-2 rounded-md border border-status-positive/40 bg-status-positive/10 px-4 py-2.5 text-sm status-positive">
            <Check className="h-4 w-4" />
            <span>{td.pairSuccess.replace('{name}', pairedName)}</span>
          </div>
        )}

        {offer && remaining > 0 && (
          <div className="flex flex-col items-center gap-4 border-t border-border pt-4 sm:flex-row sm:items-center">
            <QRCode value={pairingDeepLink(window.location.origin, offer.secret)} label={td.pairTitle} />
            <div className="space-y-3 text-center sm:text-left">
              <div>
                <div className="text-[11px] font-semibold uppercase tracking-wider text-muted-foreground">{td.pairCode}</div>
                <div className="font-mono text-3xl font-semibold tracking-[0.2em] tabular-nums" data-testid="pairing-code">
                  {offer.code}
                </div>
              </div>
              <div className="text-sm text-muted-foreground">
                {td.pairExpiresIn} <span className="font-mono tabular-nums text-foreground">{mm}:{ss}</span>
              </div>
              <div className="text-xs text-muted-foreground">{td.pairWaiting}</div>
            </div>
          </div>
        )}
        {offer && remaining <= 0 && <p className="text-sm status-warning">{td.pairExpired}</p>}
      </GlassPanel>

      <GlassPanel className="space-y-4">
        <div>
          <h2 className="text-base font-bold">{td.listTitle}</h2>
          <p className="text-xs text-muted-foreground">{td.listSubtitle}</p>
        </div>
        {devices.length === 0 ? (
          <EmptyState icon={<Smartphone className="h-6 w-6" />} title={td.noDevices} />
        ) : (
          <ul className="divide-y divide-border">
            {devices.map((d) => {
              const elevated = d.elevated_until && new Date(d.elevated_until).getTime() > Date.now();
              return (
                <li key={d.id} className="flex flex-wrap items-center justify-between gap-3 py-3">
                  <div className="min-w-0 space-y-1">
                    {editing?.id === d.id ? (
                      <form onSubmit={saveRename} className="flex items-center gap-2">
                        <Input
                          value={editing.name}
                          maxLength={64}
                          onChange={(e) => setEditing({ id: d.id, name: e.target.value })}
                          aria-label={td.rename}
                          className="h-8 max-w-xs"
                          autoFocus
                        />
                        <Button type="submit" size="sm" aria-label={t.app.save}>
                          <Check className="h-3.5 w-3.5" />
                        </Button>
                        <Button type="button" variant="ghost" size="sm" onClick={() => setEditing(null)} aria-label={t.app.cancel}>
                          <X className="h-3.5 w-3.5" />
                        </Button>
                      </form>
                    ) : (
                      <div className="flex items-center gap-2 font-semibold">
                        <span className="truncate">{d.name}</span>
                        <span className="text-xs font-normal text-muted-foreground">
                          {d.platform === 'ios' ? 'iOS' : d.platform === 'android' ? 'Android' : d.platform}
                          {d.model ? ` · ${d.model}` : ''}
                          {d.app_version ? ` · v${d.app_version}` : ''}
                        </span>
                      </div>
                    )}
                    <div className="flex flex-wrap items-center gap-2 text-xs text-muted-foreground">
                      <span>
                        {td.lastSeen}: {formatDateTime(d.last_seen_at, locale, td.never)}
                      </span>
                      <span>·</span>
                      <span>
                        {td.pairedOn}: {formatDateTime(d.created_at, locale, td.never)}
                      </span>
                      {d.has_biometric_key ? (
                        <StatusPill tone="info">
                          <Fingerprint className="h-3 w-3" />
                          {td.biometric}
                        </StatusPill>
                      ) : (
                        <StatusPill tone="neutral">{td.noBiometric}</StatusPill>
                      )}
                      {elevated && (
                        <StatusPill tone="warning">
                          <ShieldCheck className="h-3 w-3" />
                          {td.elevated}
                        </StatusPill>
                      )}
                    </div>
                  </div>
                  <div className="flex items-center gap-2">
                    <Button variant="ghost" size="sm" onClick={() => setEditing({ id: d.id, name: d.name })}>
                      <Pencil className="h-3.5 w-3.5" />
                      <span>{td.rename}</span>
                    </Button>
                    <Button variant="ghost" size="sm" onClick={() => void revoke(d)}>
                      <Trash2 className="h-3.5 w-3.5 status-critical" />
                      <span>{td.revoke}</span>
                    </Button>
                  </div>
                </li>
              );
            })}
          </ul>
        )}
      </GlassPanel>

      <GlassPanel className="space-y-4">
        <div>
          <h2 className="text-base font-bold">{td.auditTitle}</h2>
          <p className="text-xs text-muted-foreground">{td.auditSubtitle}</p>
        </div>
        {events.length === 0 ? (
          <p className="text-sm text-muted-foreground">{td.noAudit}</p>
        ) : (
          <ul className="divide-y divide-border text-sm">
            {events.map((e) => (
              <li key={e.id} className="flex flex-wrap items-baseline justify-between gap-2 py-2">
                <div className="min-w-0">
                  <span className="font-medium">{td.actions[e.action] ?? e.action}</span>
                  {e.action === 'admin.action' && e.detail && (
                    <span className="ml-2 font-mono text-xs text-muted-foreground">{e.detail}</span>
                  )}
                </div>
                <div className="flex items-center gap-2 text-xs text-muted-foreground">
                  <span>{td.actors[e.actor_kind] ?? e.actor_kind}</span>
                  <span className="font-mono tabular-nums">{formatDateTime(e.created_at, locale, td.never)}</span>
                </div>
              </li>
            ))}
          </ul>
        )}
      </GlassPanel>
    </div>
  );
}

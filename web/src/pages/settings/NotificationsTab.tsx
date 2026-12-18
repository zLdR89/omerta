import React, { useCallback, useEffect, useState } from 'react';
import { Bell, CalendarRange, History, Plus, Send, Trash2 } from 'lucide-react';
import {
  api,
  type FinancialDigest,
  type NotificationChannel,
  type NotificationDelivery,
  type NotificationPreset,
} from '../../lib/api';
import { useAuth } from '../../lib/auth';
import { useI18n } from '../../i18n/context';
import { formatDateTime } from '../../lib/money';
import {
  Button,
  GlassPanel,
  Input,
  Modal,
  Select,
  StatusPill,
} from '../../components/ui';

const ALL_EVENTS = [
  'consent_expiring',
  'price_increase',
  'cancellation_deadline',
  'budget_exceeded',
  'weekly_digest',
  'monthly_digest',
] as const;

export function NotificationsTab() {
  const { workspaces, activeWorkspace } = useAuth();
  const { locale, t } = useI18n();

  const [channels, setChannels] = useState<NotificationChannel[]>([]);
  const [name, setName] = useState('');
  const [preset, setPreset] = useState<NotificationPreset>('home_assistant');
  const [workspaceId, setWorkspaceId] = useState('');
  const [url, setUrl] = useState('');
  const [token, setToken] = useState('');
  const [service, setService] = useState('notify.mobile_app');
  const [topic, setTopic] = useState('omerta-alerts');
  const [roomId, setRoomId] = useState('');
  const [headerName, setHeaderName] = useState('');
  const [headerValue, setHeaderValue] = useState('');
  const [events, setEvents] = useState<string[]>([...ALL_EVENTS]);

  const [creating, setCreating] = useState(false);
  const [testingId, setTestingId] = useState<string | null>(null);
  const [banner, setBanner] = useState('');
  const [error, setError] = useState('');

  const [logChannel, setLogChannel] = useState<NotificationChannel | null>(null);
  const [deliveries, setDeliveries] = useState<NotificationDelivery[]>([]);

  const [digestWsId, setDigestWsId] = useState('');
  const [digestPeriod, setDigestPeriod] = useState<'weekly' | 'monthly'>('weekly');
  const [digestBusy, setDigestBusy] = useState(false);
  const [digestPreview, setDigestPreview] = useState<FinancialDigest | null>(null);

  const loadChannels = useCallback(async () => {
    try {
      const res = await api.listNotificationChannels();
      setChannels(res.channels || []);
    } catch {
      setChannels([]);
    }
  }, []);

  useEffect(() => {
    void loadChannels();
  }, [loadChannels]);

  function toggleEvent(ev: string) {
    setEvents((prev) => (prev.includes(ev) ? prev.filter((x) => x !== ev) : [...prev, ev]));
  }

  function eventLabel(ev: string): string {
    switch (ev) {
      case 'consent_expiring':
        return t.phase25.eventConsent;
      case 'price_increase':
        return t.phase25.eventPrice;
      case 'cancellation_deadline':
        return t.phase25.eventCancel;
      case 'budget_exceeded':
        return t.phase25.eventBudget;
      case 'weekly_digest':
        return t.phase25.eventWeeklyDigest;
      case 'monthly_digest':
        return t.phase25.eventMonthlyDigest;
      default:
        return ev;
    }
  }

  function presetLabel(p: NotificationPreset): string {
    switch (p) {
      case 'home_assistant':
        return t.phase25.presetHomeAssistant;
      case 'ntfy':
        return t.phase25.presetNtfy;
      case 'matrix':
        return t.phase25.presetMatrix;
      default:
        return t.phase25.presetCustom;
    }
  }

  async function handleCreate(e: React.FormEvent) {
    e.preventDefault();
    if (!name.trim() || !url.trim() || events.length === 0) return;
    setCreating(true);
    setError('');
    setBanner('');
    try {
      await api.createNotificationChannel({
        name: name.trim(),
        preset,
        workspace_id: workspaceId || null,
        config: {
          url: url.trim(),
          ...(token.trim() ? { token: token.trim() } : {}),
          ...(preset === 'home_assistant' && service.trim() ? { service: service.trim() } : {}),
          ...(preset === 'ntfy' && topic.trim() ? { topic: topic.trim() } : {}),
          ...(preset === 'matrix' && roomId.trim() ? { room_id: roomId.trim() } : {}),
          ...(preset === 'custom' && headerName.trim()
            ? { header_name: headerName.trim(), header_value: headerValue.trim() }
            : {}),
        },
        events,
        enabled: true,
      });
      setName('');
      setUrl('');
      setToken('');
      setRoomId('');
      setHeaderName('');
      setHeaderValue('');
      setBanner(`${t.phase25.addChannel} OK`);
      await loadChannels();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to create channel');
    } finally {
      setCreating(false);
    }
  }

  async function handleToggle(ch: NotificationChannel) {
    setError('');
    try {
      await api.updateNotificationChannel(ch.id, { enabled: !ch.enabled });
      await loadChannels();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to update channel');
    }
  }

  async function handleDelete(id: string) {
    setError('');
    try {
      await api.deleteNotificationChannel(id);
      await loadChannels();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to delete channel');
    }
  }

  async function handleTest(ch: NotificationChannel) {
    setTestingId(ch.id);
    setError('');
    setBanner('');
    try {
      await api.testNotificationChannel(ch.id);
      setBanner(`${ch.name}: ${t.phase25.testSent}`);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Test delivery failed');
    } finally {
      setTestingId(null);
    }
  }

  async function openDeliveries(ch: NotificationChannel) {
    setLogChannel(ch);
    try {
      const res = await api.listNotificationDeliveries(ch.id);
      setDeliveries(res.deliveries || []);
    } catch {
      setDeliveries([]);
    }
  }

  async function handleDigest(send: boolean) {
    const ws = digestWsId || activeWorkspace?.id || workspaces[0]?.id;
    if (!ws) return;
    setDigestBusy(true);
    setError('');
    setBanner('');
    try {
      const res = await api.triggerWorkspaceDigest(ws, digestPeriod, send);
      setDigestPreview(res.digest);
      if (send) {
        setBanner(
          res.sent > 0
            ? `${res.digest.title} — delivered to ${res.sent} channel(s).`
            : `${res.digest.title} — no enabled channels subscribed to ${digestPeriod}_digest.`
        );
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Digest failed');
    } finally {
      setDigestBusy(false);
    }
  }

  return (
    <div className="space-y-6">
      {banner && (
        <div className="rounded-md border border-status-positive/40 bg-status-positive/10 px-4 py-2.5 text-sm status-positive">
          {banner}
        </div>
      )}
      {error && (
        <div className="rounded-md border border-status-critical/40 bg-status-critical/10 px-4 py-2.5 text-sm status-critical">
          {error}
        </div>
      )}

      {/* Existing Channels */}
      <GlassPanel className="space-y-4">
        <div className="flex items-start gap-2.5">
          <Bell className="h-5 w-5 text-primary shrink-0 mt-0.5" />
          <div>
            <h2 className="text-base font-bold">{t.phase25.notificationsTitle}</h2>
            <p className="text-xs text-muted-foreground">{t.phase25.notificationsSubtitle}</p>
          </div>
        </div>

        {channels.length === 0 ? (
          <p className="text-sm text-muted-foreground">No notification channels configured yet.</p>
        ) : (
          <div className="space-y-2.5">
            {channels.map((ch) => {
              const wsName = ch.workspace_id
                ? workspaces.find((w) => w.id === ch.workspace_id)?.name || ch.workspace_id
                : t.phase25.tokenScopeAll;
              return (
                <div
                  key={ch.id}
                  className="rounded-md border border-border bg-muted/25 p-3.5 flex flex-col gap-2.5 sm:flex-row sm:items-center sm:justify-between"
                >
                  <div className="space-y-1 min-w-0">
                    <div className="flex items-center gap-2 flex-wrap">
                      <span className="font-semibold text-sm">{ch.name}</span>
                      <StatusPill tone="info">{ch.preset}</StatusPill>
                      <StatusPill tone={ch.enabled ? 'positive' : 'neutral'}>
                        {ch.enabled ? t.settings.rules.enabled : t.settings.rules.disabled}
                      </StatusPill>
                    </div>
                    <div className="text-xs text-muted-foreground flex flex-wrap gap-2">
                      <span>{wsName}</span>
                      <span>•</span>
                      <span className="font-data">{ch.events.join(', ')}</span>
                    </div>
                  </div>
                  <div className="flex flex-wrap items-center gap-1.5 shrink-0">
                    <Button
                      size="sm"
                      variant="secondary"
                      disabled={testingId === ch.id}
                      onClick={() => void handleTest(ch)}
                    >
                      <Send className="h-3.5 w-3.5" />
                      <span>{testingId === ch.id ? t.app.loading : t.phase25.sendTest}</span>
                    </Button>
                    <Button size="sm" variant="outline" onClick={() => void handleToggle(ch)}>
                      {ch.enabled ? t.settings.rules.disabled : t.settings.rules.enabled}
                    </Button>
                    <Button size="sm" variant="ghost" onClick={() => void openDeliveries(ch)} title={t.phase25.deliveries}>
                      <History className="h-3.5 w-3.5" />
                    </Button>
                    <Button size="sm" variant="ghost" onClick={() => void handleDelete(ch.id)} aria-label={t.app.delete}>
                      <Trash2 className="h-3.5 w-3.5 status-critical" />
                    </Button>
                  </div>
                </div>
              );
            })}
          </div>
        )}
      </GlassPanel>

      {/* Add Notification Channel Form */}
      <GlassPanel variant="featured" className="space-y-4">
        <h3 className="text-base font-bold">{t.phase25.addChannel}</h3>

        <form onSubmit={handleCreate} className="space-y-4">
          <div className="grid gap-3 sm:grid-cols-3">
            <div className="space-y-1">
              <label className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">
                {t.settings.workspaces.name}
              </label>
              <Input
                value={name}
                onChange={(e) => setName(e.target.value)}
                placeholder="Home Assistant Phone"
                required
              />
            </div>

            <div className="space-y-1">
              <label className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">
                Preset
              </label>
              <Select
                value={preset}
                onChange={(e) => setPreset(e.target.value as NotificationPreset)}
                className="w-full"
              >
                <option value="home_assistant">{presetLabel('home_assistant')}</option>
                <option value="ntfy">{presetLabel('ntfy')}</option>
                <option value="matrix">{presetLabel('matrix')}</option>
                <option value="custom">{presetLabel('custom')}</option>
              </Select>
            </div>

            <div className="space-y-1">
              <label className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">
                {t.settings.workspaces.title}
              </label>
              <Select
                value={workspaceId}
                onChange={(e) => setWorkspaceId(e.target.value)}
                className="w-full"
              >
                <option value="">{t.phase25.tokenScopeAll}</option>
                {workspaces.map((w) => (
                  <option key={w.id} value={w.id}>
                    {w.name}
                  </option>
                ))}
              </Select>
            </div>
          </div>

          {/* Preset-specific fields */}
          <div className="grid gap-3 sm:grid-cols-2">
            <div className="space-y-1">
              <label className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">
                {preset === 'home_assistant'
                  ? 'Home Assistant Base URL or Webhook URL'
                  : preset === 'ntfy'
                    ? 'ntfy Server URL'
                    : preset === 'matrix'
                      ? 'Matrix Homeserver URL'
                      : 'Webhook URL'}
              </label>
              <Input
                type="url"
                value={url}
                onChange={(e) => setUrl(e.target.value)}
                placeholder={
                  preset === 'home_assistant'
                    ? 'https://homeassistant.example.local'
                    : preset === 'ntfy'
                      ? 'https://ntfy.sh'
                      : preset === 'matrix'
                        ? 'https://matrix.example.org'
                        : 'https://hooks.example.org/omerta'
                }
                className="font-data text-xs"
                required
              />
            </div>

            {preset === 'home_assistant' && (
              <div className="space-y-1">
                <label className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">
                  Notify Service (optional if webhook URL)
                </label>
                <Input
                  value={service}
                  onChange={(e) => setService(e.target.value)}
                  placeholder="notify.mobile_app_phone"
                  className="font-data text-xs"
                />
              </div>
            )}

            {preset === 'ntfy' && (
              <div className="space-y-1">
                <label className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">
                  Topic
                </label>
                <Input
                  value={topic}
                  onChange={(e) => setTopic(e.target.value)}
                  placeholder="omerta-alerts"
                  className="font-data text-xs"
                  required
                />
              </div>
            )}

            {preset === 'matrix' && (
              <div className="space-y-1">
                <label className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">
                  Room ID
                </label>
                <Input
                  value={roomId}
                  onChange={(e) => setRoomId(e.target.value)}
                  placeholder="!abcdef:example.org"
                  className="font-data text-xs"
                  required
                />
              </div>
            )}

            {preset === 'custom' && (
              <div className="grid grid-cols-2 gap-2">
                <div className="space-y-1">
                  <label className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">
                    Header Name (optional)
                  </label>
                  <Input
                    value={headerName}
                    onChange={(e) => setHeaderName(e.target.value)}
                    placeholder="X-Webhook-Secret"
                    className="font-data text-xs"
                  />
                </div>
                <div className="space-y-1">
                  <label className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">
                    Header Value
                  </label>
                  <Input
                    type="password"
                    value={headerValue}
                    onChange={(e) => setHeaderValue(e.target.value)}
                    className="font-data text-xs"
                  />
                </div>
              </div>
            )}

            {preset !== 'custom' && (
              <div className="space-y-1 sm:col-span-2">
                <label className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">
                  {preset === 'home_assistant'
                    ? 'Long-Lived Access Token (encrypted with AES-256-GCM)'
                    : preset === 'matrix'
                      ? 'Matrix Access Token (encrypted with AES-256-GCM)'
                      : 'Bearer Token (optional, encrypted with AES-256-GCM)'}
                </label>
                <Input
                  type="password"
                  value={token}
                  onChange={(e) => setToken(e.target.value)}
                  placeholder="Secret token (never returned in API responses)"
                  className="font-data text-xs"
                />
              </div>
            )}
          </div>

          {/* Events Checkboxes */}
          <div className="space-y-1.5">
            <div className="text-xs font-semibold uppercase tracking-wider text-muted-foreground">
              Alert Events
            </div>
            <div className="flex flex-wrap gap-2">
              {ALL_EVENTS.map((ev) => {
                const active = events.includes(ev);
                return (
                  <button
                    key={ev}
                    type="button"
                    onClick={() => toggleEvent(ev)}
                    className={`rounded-full border px-3 py-1 text-xs font-medium transition-colors ${
                      active
                        ? 'border-primary bg-primary/15 text-primary'
                        : 'border-border bg-card text-muted-foreground hover:text-foreground'
                    }`}
                  >
                    {eventLabel(ev)}
                  </button>
                );
              })}
            </div>
          </div>

          <Button type="submit" disabled={creating || events.length === 0}>
            <Plus className="h-4 w-4" />
            <span>{creating ? t.app.loading : t.phase25.addChannel}</span>
          </Button>
        </form>
      </GlassPanel>

      {/* Weekly / Monthly Financial Digest Preview & Send */}
      {workspaces.length > 0 && (
        <GlassPanel className="space-y-4">
          <div>
            <div className="flex items-center gap-2">
              <CalendarRange className="h-4 w-4 text-primary" />
              <h2 className="text-base font-bold">{t.phase25.digestTitle}</h2>
            </div>
            <p className="text-xs text-muted-foreground mt-0.5">{t.phase25.digestSubtitle}</p>
          </div>

          <div className="flex flex-wrap items-center gap-2.5">
            {workspaces.length > 1 && (
              <Select
                aria-label="Digest workspace"
                value={digestWsId || activeWorkspace?.id || workspaces[0]?.id || ''}
                onChange={(e) => setDigestWsId(e.target.value)}
                className="h-9 text-xs"
              >
                {workspaces.map((w) => (
                  <option key={w.id} value={w.id}>
                    {w.name}
                  </option>
                ))}
              </Select>
            )}
            <Select
              aria-label="Digest period"
              value={digestPeriod}
              onChange={(e) => setDigestPeriod(e.target.value as 'weekly' | 'monthly')}
              className="h-9 text-xs"
            >
              <option value="weekly">{t.phase25.digestWeekly}</option>
              <option value="monthly">{t.phase25.digestMonthly}</option>
            </Select>
            <Button type="button" variant="outline" size="sm" disabled={digestBusy} onClick={() => void handleDigest(false)}>
              <span>{t.phase25.digestPreview}</span>
            </Button>
            <Button type="button" size="sm" disabled={digestBusy} onClick={() => void handleDigest(true)}>
              <Send className="h-3.5 w-3.5" />
              <span>{t.phase25.digestSend}</span>
            </Button>
          </div>

          {digestPreview && (
            <div className="rounded-md border border-border bg-muted/30 p-3.5 space-y-1.5">
              <div className="text-xs font-bold text-foreground">{digestPreview.title}</div>
              <pre className="whitespace-pre-wrap font-data text-xs text-muted-foreground leading-relaxed">
                {digestPreview.message}
              </pre>
            </div>
          )}
        </GlassPanel>
      )}

      {/* Delivery Log Modal */}
      <Modal
        open={!!logChannel}
        title={`${t.phase25.deliveries}: ${logChannel?.name || ''}`}
        onClose={() => setLogChannel(null)}
        maxWidth="max-w-2xl"
      >
        {deliveries.length === 0 ? (
          <p className="text-sm text-muted-foreground">No deliveries logged yet.</p>
        ) : (
          <div className="space-y-2 max-h-96 overflow-y-auto">
            {deliveries.map((d) => (
              <div key={d.id} className="rounded-md border border-border bg-muted/25 p-3 text-xs space-y-1">
                <div className="flex items-center justify-between gap-2">
                  <div className="flex items-center gap-2">
                    <StatusPill tone={d.status === 'sent' ? 'positive' : 'critical'}>{d.status}</StatusPill>
                    <span className="font-data font-semibold">{d.event_type}</span>
                  </div>
                  <span className="font-data text-muted-foreground">{formatDateTime(d.sent_at, locale)}</span>
                </div>
                <div className="font-data text-[11px] text-muted-foreground truncate">{d.dedup_key}</div>
                {d.error_message && <div className="status-critical">{d.error_message}</div>}
              </div>
            ))}
          </div>
        )}
      </Modal>
    </div>
  );
}

import React, { useEffect, useState } from 'react';
import { Link2 } from 'lucide-react';
import { api } from '../../lib/api';
import { ssoErrorText, takeSSOResult } from '../../lib/sso';
import { useI18n } from '../../i18n/context';
import { Field, FormError } from '../../components/AuthShell';
import { Button, GlassPanel } from '../../components/ui';

type Connection = Awaited<ReturnType<typeof api.oidcConnection>>;

/** Connects the own user with the server's identity provider. Hidden when there is none. */
export function SSOCard() {
  const { t } = useI18n();
  const ts = t.sharing.sso;
  const [result] = useState(takeSSOResult);
  const [conn, setConn] = useState<Connection | null>(null);
  const [password, setPassword] = useState('');
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState('');
  const [error, setError] = useState(() => ssoErrorText(ts.errors, result.error));

  useEffect(() => {
    let live = true;
    api.oidcConnection().then((c) => live && setConn(c), () => undefined);
    return () => {
      live = false;
    };
  }, []);

  if (!conn?.available) return null;
  const named = (text: string) => text.replace('{name}', conn.name);

  async function run(action: () => Promise<void>) {
    setBusy(true);
    setError('');
    setMessage('');
    try {
      await action();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  }

  function connect(e: React.FormEvent) {
    e.preventDefault();
    void run(async () => window.location.assign((await api.connectOIDC(password)).url));
  }

  function disconnect() {
    if (!window.confirm(named(ts.disconnectConfirm))) return;
    void run(async () => {
      await api.disconnectOIDC();
      setConn({ ...conn!, connected: false });
      setMessage(ts.disconnected);
    });
  }

  const note = message || (result.connected && conn.connected ? named(ts.done) : '');
  return (
    <GlassPanel className="space-y-4">
      <div className="flex items-center gap-2">
        <Link2 className="h-4 w-4 text-primary" />
        <div>
          <h2 className="text-base font-bold">{named(ts.title)}</h2>
          <p className="text-xs text-muted-foreground">{conn.connected ? ts.connected : ts.hint}</p>
        </div>
      </div>
      {note && <p role="status" className="text-sm status-positive">{note}</p>}
      <FormError>{error}</FormError>
      {conn.connected ? (
        conn.has_password ? (
          <Button variant="outline" size="sm" disabled={busy} onClick={disconnect}>
            {ts.disconnect}
          </Button>
        ) : (
          <p className="text-xs text-muted-foreground">{ts.noPassword}</p>
        )
      ) : (
        <form onSubmit={connect} className="max-w-sm space-y-3">
          <Field id="sso-password" label={t.sharing.account.current} type="password" required autoComplete="current-password" value={password} onChange={(e) => setPassword(e.target.value)} />
          <Button type="submit" size="sm" disabled={busy}>
            {ts.connect}
          </Button>
        </form>
      )}
    </GlassPanel>
  );
}

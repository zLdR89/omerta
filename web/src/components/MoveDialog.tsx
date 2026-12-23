import { useEffect, useState } from 'react';
import { api, type MoveResult, type Workspace } from '../lib/api';
import { useI18n } from '../i18n/context';
import type { TranslationDict } from '../i18n/en';
import { FormError } from './AuthShell';
import { Button, Modal, Select, SkeletonRows } from './ui';

export interface MoveSubject {
  kind: 'account' | 'connection';
  id: string;
  label: string;
  workspaceId: string;
}

/** What a move changes, one line per effect; effects that do not occur are left out. */
export function moveLines(r: MoveResult, tm: TranslationDict['move']): string[] {
  const n = (text: string, value: number) => text.replace('{n}', String(value));
  const lines = [n(tm.moved, r.transactions)];
  if (r.categorized > 0) lines.push(n(tm.categorized, r.categorized));
  if (r.categories_created.length > 0) lines.push(tm.created.replace('{names}', r.categories_created.join(', ')));
  if (r.contracts_cleared > 0) lines.push(n(tm.contracts, r.contracts_cleared));
  if (r.persons_cleared > 0 || r.account_persons_cleared > 0) lines.push(tm.persons);
  if (r.transfers_reopened > 0) lines.push(n(tm.transfers, r.transfers_reopened));
  if (r.shares_ended > 0) lines.push(n(tm.shares, r.shares_ended));
  if (r.links_split > 0) lines.push(n(tm.links, r.links_split));
  if (r.connection_moved) lines.push(tm.connection);
  return lines;
}

/** Shows what moving an account or connection changes, then moves it. */
export function MoveDialog({
  subject,
  targets,
  initialTarget,
  onClose,
  onMoved,
}: {
  subject: MoveSubject;
  targets: Workspace[];
  initialTarget?: string;
  onClose: () => void;
  onMoved: (target: Workspace, result: MoveResult) => void;
}) {
  const { t } = useI18n();
  const [targetId, setTargetId] = useState(initialTarget || targets[0]?.id || '');
  const [preview, setPreview] = useState<MoveResult | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');

  useEffect(() => {
    if (!targetId) return;
    let stale = false;
    setPreview(null);
    setError('');
    const load =
      subject.kind === 'account'
        ? api.previewMoveAccount(subject.workspaceId, subject.id, targetId)
        : api.previewMoveConnection(subject.workspaceId, subject.id, targetId);
    load.then(
      (r) => !stale && setPreview(r),
      (err) => !stale && setError(err instanceof Error ? err.message : String(err))
    );
    return () => {
      stale = true;
    };
  }, [subject.kind, subject.id, subject.workspaceId, targetId]);

  async function submit() {
    const target = targets.find((w) => w.id === targetId);
    if (!target || !preview) return;
    setBusy(true);
    setError('');
    try {
      const moved =
        subject.kind === 'account'
          ? await api.moveAccount(subject.workspaceId, subject.id, targetId)
          : await api.moveConnection(subject.workspaceId, subject.id, targetId);
      onMoved(target, moved.move ?? preview);
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
      setBusy(false);
    }
  }

  return (
    <Modal open title={t.move.title.replace('{name}', subject.label)} onClose={onClose} maxWidth="max-w-md">
      <div className="space-y-4">
        <Select
          value={targetId}
          disabled={busy}
          onChange={(e) => setTargetId(e.target.value)}
          className="w-full"
          aria-label={t.settings.workspaces.targetWorkspace}
        >
          {targets.map((w) => (
            <option key={w.id} value={w.id}>
              {w.name} ({t.workspaceKinds[w.kind] || w.kind})
            </option>
          ))}
        </Select>
        {preview ? (
          <ul className="list-disc space-y-1.5 pl-5 text-sm" aria-label={t.move.preview}>
            {moveLines(preview, t.move).map((line) => (
              <li key={line}>{line}</li>
            ))}
          </ul>
        ) : (
          !error && <SkeletonRows count={3} />
        )}
        <FormError>{error}</FormError>
        <div className="flex justify-end gap-2">
          <Button variant="outline" onClick={onClose}>
            {t.app.cancel}
          </Button>
          <Button disabled={busy || !preview} onClick={() => void submit()}>
            {t.settings.workspaces.moveButton}
          </Button>
        </div>
      </div>
    </Modal>
  );
}

import React, { useState } from 'react';
import { Check, Pencil, Plus, Trash2, Users, X } from 'lucide-react';
import { api, type Person } from '../../lib/api';
import { useAccess } from '../../lib/access';
import { useAuth } from '../../lib/auth';
import { useI18n } from '../../i18n/context';
import { Button, GlassPanel, Input, PersonBadge, personShortLabel } from '../../components/ui';

export function PersonsTab() {
  const { activeWorkspace, persons, refreshPersons } = useAuth();
  const { t } = useI18n();
  const { edit } = useAccess();

  const [personName, setPersonName] = useState('');
  const [personShortName, setPersonShortName] = useState('');
  const [personShared, setPersonShared] = useState(false);

  const [editingId, setEditingId] = useState<string | null>(null);
  const [editName, setEditName] = useState('');
  const [editShortName, setEditShortName] = useState('');
  const [editShared, setEditShared] = useState(false);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState('');

  async function handleCreatePerson(e: React.FormEvent) {
    e.preventDefault();
    if (!activeWorkspace || !personName.trim()) return;
    setError('');
    try {
      await api.createPerson(activeWorkspace.id, {
        name: personName.trim(),
        short_name: personShortName.trim(),
        is_shared: personShared,
      });
      setPersonName('');
      setPersonShortName('');
      setPersonShared(false);
      await refreshPersons();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to create person');
    }
  }

  function startEdit(p: Person) {
    setEditingId(p.id);
    setEditName(p.name);
    setEditShortName(p.short_name || '');
    setEditShared(p.is_shared);
    setError('');
  }

  async function handleSaveEdit(e: React.FormEvent) {
    e.preventDefault();
    if (!activeWorkspace || !editingId || !editName.trim()) return;
    setSaving(true);
    setError('');
    try {
      await api.updatePerson(activeWorkspace.id, editingId, {
        name: editName.trim(),
        short_name: editShortName.trim(),
        is_shared: editShared,
      });
      setEditingId(null);
      await refreshPersons();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to update person');
    } finally {
      setSaving(false);
    }
  }

  async function handleDeletePerson(personId: string) {
    if (!activeWorkspace) return;
    setError('');
    try {
      await api.deletePerson(activeWorkspace.id, personId);
      if (editingId === personId) setEditingId(null);
      await refreshPersons();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to delete person');
    }
  }

  return (
    <div className="space-y-6">
      {error && (
        <div className="rounded-md border border-status-critical/40 bg-status-critical/10 px-4 py-2.5 text-sm status-critical">
          {error}
        </div>
      )}

      <GlassPanel className="space-y-4">
        <div className="flex items-center gap-2">
          <Users className="h-4 w-4 text-primary" />
          <div>
            <h2 className="text-base font-bold">
              {t.settings.workspaces.personsTitle} ({activeWorkspace?.name})
            </h2>
            <p className="text-xs text-muted-foreground">{t.settings.workspaces.personsSubtitle}</p>
          </div>
        </div>

        {persons.length > 0 && (
          <div className="space-y-2">
            {persons.map((p) =>
              editingId === p.id ? (
                <form
                  key={p.id}
                  onSubmit={handleSaveEdit}
                  className="flex flex-wrap items-center gap-2.5 rounded-md border border-primary/40 bg-muted/35 p-2.5"
                >
                  <Input
                    value={editName}
                    onChange={(e) => setEditName(e.target.value)}
                    placeholder={t.settings.workspaces.personName}
                    aria-label={t.settings.workspaces.personName}
                    className="h-8 max-w-[200px]"
                    required
                  />
                  <Input
                    value={editShortName}
                    onChange={(e) => setEditShortName(e.target.value)}
                    placeholder={personShortLabel(editName)}
                    aria-label={t.settings.workspaces.personShortName}
                    maxLength={8}
                    className="h-8 w-24 font-data"
                  />
                  <label className="flex items-center gap-1.5 text-xs font-medium text-muted-foreground">
                    <input
                      type="checkbox"
                      checked={editShared}
                      onChange={(e) => setEditShared(e.target.checked)}
                      className="h-4 w-4 accent-primary"
                    />
                    <span>{t.settings.workspaces.isShared}</span>
                  </label>
                  <div className="ml-auto flex items-center gap-1">
                    <Button type="submit" size="sm" disabled={saving}>
                      <Check className="h-3.5 w-3.5" />
                      <span>{t.app.save}</span>
                    </Button>
                    <Button type="button" size="sm" variant="ghost" onClick={() => setEditingId(null)}>
                      <X className="h-3.5 w-3.5" />
                    </Button>
                  </div>
                </form>
              ) : (
                <div
                  key={p.id}
                  className="flex items-center justify-between gap-2 rounded-md border border-border bg-muted/25 px-3 py-2"
                >
                  <div className="flex items-center gap-2.5 min-w-0">
                    <PersonBadge name={p.name} shortName={p.short_name} isShared={p.is_shared} compact />
                    <span className="text-sm font-medium truncate">{p.name}</span>
                  </div>
                  {edit && <div className="flex items-center gap-1 shrink-0">
                    <button
                      type="button"
                      onClick={() => startEdit(p)}
                      className="rounded p-1.5 text-muted-foreground hover:bg-muted hover:text-foreground"
                      aria-label={`${t.app.edit} ${p.name}`}
                    >
                      <Pencil className="h-3.5 w-3.5" />
                    </button>
                    <button
                      type="button"
                      onClick={() => void handleDeletePerson(p.id)}
                      className="rounded p-1.5 text-muted-foreground hover:bg-muted hover:text-foreground"
                      aria-label={`${t.app.delete} ${p.name}`}
                    >
                      <Trash2 className="h-3.5 w-3.5 status-critical" />
                    </button>
                  </div>}
                </div>
              )
            )}
          </div>
        )}

        {edit && <form onSubmit={handleCreatePerson} className="flex flex-wrap items-center gap-3 border-t border-border pt-4">
          <Input
            placeholder={t.settings.workspaces.personName}
            value={personName}
            onChange={(e) => setPersonName(e.target.value)}
            className="max-w-xs"
            required
          />
          <Input
            placeholder={personName.trim() ? personShortLabel(personName) : t.settings.workspaces.personShortName}
            aria-label={t.settings.workspaces.personShortName}
            value={personShortName}
            onChange={(e) => setPersonShortName(e.target.value)}
            maxLength={8}
            className="w-28 font-data"
          />
          <label className="flex items-center gap-2 text-xs font-medium text-muted-foreground">
            <input
              type="checkbox"
              checked={personShared}
              onChange={(e) => setPersonShared(e.target.checked)}
              className="h-4 w-4 accent-primary"
            />
            <span>{t.settings.workspaces.isShared}</span>
          </label>
          <Button type="submit" size="sm">
            <Plus className="h-3.5 w-3.5" />
            <span>{t.app.create}</span>
          </Button>
        </form>}
      </GlassPanel>
    </div>
  );
}

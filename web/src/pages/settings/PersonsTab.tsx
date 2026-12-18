import React, { useState } from 'react';
import { Plus, Trash2, Users } from 'lucide-react';
import { api } from '../../lib/api';
import { useAuth } from '../../lib/auth';
import { useI18n } from '../../i18n/context';
import { Button, GlassPanel, Input, PersonBadge } from '../../components/ui';

export function PersonsTab() {
  const { activeWorkspace, persons, refreshPersons } = useAuth();
  const { t } = useI18n();

  const [personName, setPersonName] = useState('');
  const [personShared, setPersonShared] = useState(false);
  const [error, setError] = useState('');

  async function handleCreatePerson(e: React.FormEvent) {
    e.preventDefault();
    if (!activeWorkspace || !personName.trim()) return;
    setError('');
    try {
      await api.createPerson(activeWorkspace.id, {
        name: personName.trim(),
        is_shared: personShared,
      });
      setPersonName('');
      setPersonShared(false);
      await refreshPersons();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to create person');
    }
  }

  async function handleDeletePerson(personId: string) {
    if (!activeWorkspace) return;
    setError('');
    try {
      await api.deletePerson(activeWorkspace.id, personId);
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
          <div className="flex flex-wrap gap-2">
            {persons.map((p) => (
              <div
                key={p.id}
                className="inline-flex items-center gap-2 rounded-full border border-border bg-muted/30 pl-2 pr-1.5 py-1"
              >
                <PersonBadge name={p.name} isShared={p.is_shared} />
                <button
                  type="button"
                  onClick={() => void handleDeletePerson(p.id)}
                  className="p-1 text-muted-foreground hover:text-foreground"
                  aria-label={`${t.app.delete} ${p.name}`}
                >
                  <Trash2 className="h-3 w-3 status-critical" />
                </button>
              </div>
            ))}
          </div>
        )}

        <form onSubmit={handleCreatePerson} className="flex flex-wrap items-center gap-3 border-t border-border pt-4">
          <Input
            placeholder={t.settings.workspaces.personName}
            value={personName}
            onChange={(e) => setPersonName(e.target.value)}
            className="max-w-xs"
            required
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
        </form>
      </GlassPanel>
    </div>
  );
}

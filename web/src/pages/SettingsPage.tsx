import { NavLink, Outlet } from 'react-router-dom';
import { Bell, Bot, Building2, Globe, Layers, Smartphone, UserRound, UserRoundCog, Users, UsersRound, Wand2 } from 'lucide-react';
import { useAuth } from '../lib/auth';
import { useAccess } from '../lib/access';
import { useI18n } from '../i18n/context';
import { supportUrl } from '../lib/support';
import { cn, WorkspaceKindBadge } from '../components/ui';

export function SettingsPage() {
  const { activeWorkspace, principal } = useAuth();
  const { share } = useAccess();
  const { t, locale } = useI18n();

  const globalTabs = [
    { to: '/settings/workspaces', label: t.settings.tabs.workspaces, icon: Layers },
    { to: '/settings/notifications', label: t.settings.tabs.notifications, icon: Bell },
    { to: '/settings/ai', label: t.settings.tabs.ai, icon: Bot },
    { to: '/settings/devices', label: t.settings.tabs.devices, icon: Smartphone },
    { to: '/settings/account', label: t.sharing.account.tab, icon: UserRound },
    ...(principal?.role === 'admin' ? [{ to: '/settings/users', label: t.sharing.admin.tab, icon: UserRoundCog }] : []),
  ];

  const workspaceTabs = [
    { to: '/settings/members', label: t.sharing.members.title, icon: UsersRound },
    { to: '/settings/connections', label: t.settings.tabs.connections, icon: Building2 },
    { to: '/settings/persons', label: t.settings.tabs.persons, icon: Users },
    { to: '/settings/rules', label: t.settings.tabs.rules, icon: Wand2 },
  ];

  return (
    <div className="space-y-6">
      <div>
        <h1 className="text-2xl sm:text-3xl font-bold tracking-tight">{t.settings.title}</h1>
      </div>

      <nav aria-label="Settings sections" className="grid gap-4 lg:grid-cols-2 border-b border-border pb-4">
        {/* Global Settings (All Workspaces) */}
        <div className="space-y-2">
          <div className="flex items-center gap-1.5 text-[11px] font-semibold uppercase tracking-wider text-muted-foreground">
            <Globe className="h-3.5 w-3.5 text-primary" />
            <span>{t.settings.globalGroup}</span>
          </div>
          <div className="flex flex-wrap gap-2">
            {globalTabs.map((tab) => {
              const Icon = tab.icon;
              return (
                <NavLink
                  key={tab.to}
                  to={tab.to}
                  className={({ isActive }) =>
                    cn(
                      'inline-flex items-center gap-2 rounded-md border px-3.5 py-2 text-sm font-medium transition-colors',
                      isActive
                        ? 'border-primary/40 bg-primary/15 text-primary'
                        : 'border-border bg-card text-muted-foreground hover:bg-muted hover:text-foreground'
                    )
                  }
                >
                  <Icon className="h-4 w-4" />
                  <span>{tab.label}</span>
                </NavLink>
              );
            })}
          </div>
        </div>

        {/* Active Workspace Settings: shared accounts have none of their own */}
        {!share && <div className="space-y-2">
          <div className="flex items-center gap-2 flex-wrap text-[11px] font-semibold uppercase tracking-wider text-muted-foreground">
            <span>{t.settings.workspaceGroup}:</span>
            {activeWorkspace && (
              <>
                <span className="text-foreground normal-case text-xs font-bold">{activeWorkspace.name}</span>
                <WorkspaceKindBadge
                  kind={activeWorkspace.kind}
                  label={t.workspaceKinds[activeWorkspace.kind] || activeWorkspace.kind}
                />
              </>
            )}
          </div>
          <div className="flex flex-wrap gap-2">
            {workspaceTabs.map((tab) => {
              const Icon = tab.icon;
              return (
                <NavLink
                  key={tab.to}
                  to={tab.to}
                  className={({ isActive }) =>
                    cn(
                      'inline-flex items-center gap-2 rounded-md border px-3.5 py-2 text-sm font-medium transition-colors',
                      isActive
                        ? 'border-primary/40 bg-primary/15 text-primary'
                        : 'border-border bg-card text-muted-foreground hover:bg-muted hover:text-foreground'
                    )
                  }
                >
                  <Icon className="h-4 w-4" />
                  <span>{tab.label}</span>
                </NavLink>
              );
            })}
          </div>
        </div>}
      </nav>

      <Outlet />

      <p className="pt-4 text-center text-xs text-muted-foreground">
        {t.settings.supportNote}{' '}
        <a
          href={supportUrl(locale)}
          target="_blank"
          rel="noopener noreferrer"
          className="underline underline-offset-2 transition-colors hover:text-foreground"
        >
          {t.settings.supportLink}
        </a>
      </p>
    </div>
  );
}

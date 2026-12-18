import { NavLink, Outlet } from 'react-router-dom';
import {
  ArrowLeftRight,
  BarChart3,
  Briefcase,
  FileSpreadsheet,
  Home,
  LayoutDashboard,
  LogOut,
  Moon,
  Repeat,
  Settings,
  ShieldCheck,
  Sun,
  TrendingUp,
  User,
} from 'lucide-react';
import { useAuth } from '../lib/auth';
import { useI18n } from '../i18n/context';
import { useTheme } from '../lib/theme';
import { Button, cn, Select, StatusPill } from './ui';

export function Layout() {
  const { authStatus, systemStatus, principal, workspaces, activeWorkspace, setActiveWorkspaceId, logout } = useAuth();
  const { locale, setLocale, t } = useI18n();
  const { theme, toggleTheme } = useTheme();
  const showDemoBadge =
    Boolean(systemStatus?.demo_mode || authStatus?.demo_mode) &&
    !Boolean(systemStatus?.demo_hide_badge || authStatus?.demo_hide_badge);

  const navItems = [
    { to: '/', label: t.nav.dashboard, icon: LayoutDashboard, end: true },
    { to: '/transactions', label: t.nav.transactions, icon: ArrowLeftRight },
    { to: '/contracts', label: t.nav.contracts, icon: Repeat },
    { to: '/portfolio', label: t.nav.portfolio, icon: TrendingUp },
    { to: '/analytics', label: t.nav.analytics, icon: BarChart3 },
    { to: '/import', label: t.nav.importMerge, icon: FileSpreadsheet },
    { to: '/settings/workspaces', label: t.nav.settings, icon: Settings, matchPrefix: '/settings' },
  ];

  const wordmarkSrc = theme === 'dark' ? '/icons/wordmark-dark.svg' : '/icons/wordmark-light.svg';

  const activeKindIcon =
    activeWorkspace?.kind === 'business' ? (
      <Briefcase className="h-3.5 w-3.5 text-status-info" />
    ) : activeWorkspace?.kind === 'household' ? (
      <Home className="h-3.5 w-3.5 text-status-positive" />
    ) : (
      <User className="h-3.5 w-3.5 text-primary" />
    );

  return (
    <div className="min-h-screen bg-background text-foreground flex flex-col">
      <a href="#main-content" className="skip-link">
        {t.app.skipToContent}
      </a>

      {/* Sticky Frosted Header */}
      <header className="sticky top-0 z-30 border-b border-border bg-background/85 backdrop-blur-xl safe-top">
        <div className="mx-auto flex h-16 max-w-[1440px] items-center justify-between gap-3 px-4 lg:px-6">
          <div className="flex items-center gap-3 min-w-0">
            <NavLink to="/" className="flex items-center gap-2 shrink-0" aria-label="Omerta Home">
              <img src={wordmarkSrc} alt="Omerta" className="h-8 w-auto" />
            </NavLink>
            <StatusPill tone="positive" className="hidden sm:inline-flex">
              <ShieldCheck className="h-3 w-3" />
              <span>{t.app.readOnlyBadge}</span>
            </StatusPill>
            {showDemoBadge && (
              <span title={t.app.demoBadgeTitle} className="inline-flex">
                <StatusPill tone="warning" className="font-data tracking-wider">
                  {t.app.demoBadge}
                </StatusPill>
              </span>
            )}
          </div>

          <div className="flex items-center gap-2 min-w-0">
            {/* Workspace Switcher */}
            {workspaces.length > 0 && activeWorkspace && (
              <div className="flex items-center gap-1.5">
                <span className="hidden sm:inline-flex">{activeKindIcon}</span>
                <Select
                  aria-label="Workspace"
                  value={activeWorkspace.id}
                  onChange={(e) => setActiveWorkspaceId(e.target.value)}
                  className="h-9 text-xs sm:text-sm font-semibold max-w-[170px] sm:max-w-[230px]"
                >
                  {workspaces.map((ws) => (
                    <option key={ws.id} value={ws.id}>
                      {ws.name} ({t.workspaceKinds[ws.kind] || ws.kind})
                    </option>
                  ))}
                </Select>
              </div>
            )}

            {/* DE / EN Switcher */}
            <Button
              variant="outline"
              size="sm"
              onClick={() => setLocale(locale === 'de' ? 'en' : 'de')}
              className="h-9 min-w-[44px] px-2.5 font-data text-xs font-semibold uppercase"
              aria-label="Language"
            >
              {locale.toUpperCase()}
            </Button>

            {/* Dark / Light Toggle */}
            <Button
              variant="outline"
              size="sm"
              onClick={toggleTheme}
              className="h-9 w-9 min-w-[44px] px-0"
              aria-label={theme === 'dark' ? t.app.lightMode : t.app.darkMode}
              title={theme === 'dark' ? t.app.lightMode : t.app.darkMode}
            >
              {theme === 'dark' ? <Sun className="h-4 w-4" /> : <Moon className="h-4 w-4" />}
            </Button>

            {/* Sign out */}
            <Button
              variant="ghost"
              size="sm"
              onClick={() => void logout()}
              className="h-9 min-w-[44px] px-2.5 text-muted-foreground hover:text-foreground"
              aria-label={t.app.logout}
              title={principal?.email ? `${t.app.logout} (${principal.email})` : t.app.logout}
            >
              <LogOut className="h-4 w-4" />
              <span className="hidden md:inline">{t.app.logout}</span>
            </Button>
          </div>
        </div>
      </header>

      <div className="mx-auto flex w-full max-w-[1440px] flex-1">
        {/* Desktop Sidebar */}
        <aside className="hidden lg:flex lg:w-64 lg:shrink-0 lg:flex-col border-r border-border px-3 py-5">
          <nav aria-label="Main navigation" className="space-y-1">
            {navItems.map((item) => {
              const Icon = item.icon;
              return (
                <NavLink
                  key={item.to}
                  to={item.to}
                  end={item.end}
                  className={({ isActive }) => {
                    const active =
                      isActive ||
                      (item.matchPrefix ? window.location.pathname.startsWith(item.matchPrefix) : false);
                    return cn(
                      'flex items-center gap-3 rounded-md px-3 py-2.5 text-sm font-medium transition-colors',
                      active
                        ? 'bg-primary/15 text-primary border border-primary/25'
                        : 'text-muted-foreground hover:bg-muted hover:text-foreground border border-transparent'
                    );
                  }}
                >
                  <Icon className="h-4 w-4 shrink-0" />
                  <span>{item.label}</span>
                </NavLink>
              );
            })}
          </nav>

          <div className="mt-auto pt-6 px-3">
            <div className="rounded-lg border border-border bg-muted/40 p-3 text-xs text-muted-foreground">
              <div className="flex items-center gap-1.5 font-semibold text-foreground">
                <ShieldCheck className="h-3.5 w-3.5 text-status-positive" />
                <span>{t.app.readOnlyBadge}</span>
              </div>
              <p className="mt-1 leading-relaxed">
                {principal?.email}
              </p>
            </div>
          </div>
        </aside>

        {/* Main Content */}
        <main
          id="main-content"
          className="flex-1 min-w-0 px-4 py-6 pb-24 lg:px-8 lg:py-8 lg:pb-10"
        >
          <div className="mx-auto max-w-[1280px]">
            <Outlet />
          </div>
        </main>
      </div>

      {/* Mobile Bottom Navigation (>= 44px touch targets + safe-area) */}
      <nav
        aria-label="Mobile navigation"
        className="fixed bottom-0 inset-x-0 z-30 border-t border-border bg-background/95 backdrop-blur-xl lg:hidden safe-bottom"
      >
        <div className="grid grid-cols-7">
          {navItems.map((item) => {
            const Icon = item.icon;
            return (
              <NavLink
                key={item.to}
                to={item.to}
                end={item.end}
                className={({ isActive }) =>
                  cn(
                    'flex min-h-[56px] flex-col items-center justify-center gap-1 px-1 py-1.5 text-[10px] font-medium transition-colors',
                    isActive ? 'text-primary' : 'text-muted-foreground'
                  )
                }
              >
                <Icon className="h-5 w-5" />
                <span className="truncate max-w-full">{item.label}</span>
              </NavLink>
            );
          })}
        </div>
      </nav>
    </div>
  );
}

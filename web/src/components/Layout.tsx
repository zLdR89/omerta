import { useEffect, useState } from 'react';
import { NavLink, Outlet } from 'react-router-dom';
import {
  PanelLeftClose,
  PanelLeftOpen,
  X,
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
  Sun,
  TrendingUp,
  User,
  Languages,
} from 'lucide-react';
import { useAuth } from '../lib/auth';
import { useI18n } from '../i18n/context';
import { useTheme } from '../lib/theme';
import { usePersistentState } from '../lib/usePersistentState';
import { ActionMenu, Button, cn, Select, StatusPill } from './ui';

type SidebarMode = 'auto' | 'rail' | 'full';

function useWideScreen(minWidth: number): boolean {
  const query = `(min-width: ${minWidth}px)`;
  const [wide, setWide] = useState(() => (typeof window.matchMedia === 'function' ? window.matchMedia(query).matches : true));
  useEffect(() => {
    if (typeof window.matchMedia !== 'function') return;
    const mq = window.matchMedia(query);
    const on = () => setWide(mq.matches);
    mq.addEventListener('change', on);
    return () => mq.removeEventListener('change', on);
  }, [query]);
  return wide;
}

/** Shows the active global person filter next to a page title, with a one-click reset. */
export function ActivePersonChip() {
  const { persons, personFilter, setPersonFilter } = useAuth();
  const { t } = useI18n();
  const person = persons.find((p) => p.id === personFilter);
  if (!person) return null;
  return (
    <button
      type="button"
      onClick={() => setPersonFilter('')}
      className="inline-flex items-center gap-1 rounded-full border border-primary/40 bg-primary/15 px-2.5 py-0.5 text-xs font-semibold text-primary hover:bg-primary/25"
      aria-label={t.nav.clearPerson}
      title={t.nav.clearPerson}
    >
      <User className="h-3 w-3" />
      {person.name}
      <X className="h-3 w-3" />
    </button>
  );
}

export function Layout() {
  const { authStatus, systemStatus, principal, workspaces, activeWorkspace, setActiveWorkspaceId, logout, persons, personFilter, setPersonFilter } =
    useAuth();
  const [sidebarMode, setSidebarMode] = usePersistentState<SidebarMode>('sidebar', 'auto');
  const wide = useWideScreen(1280);
  const rail = sidebarMode === 'rail' || (sidebarMode === 'auto' && !wide);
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
        <div className="mx-auto flex h-16 max-w-[1440px] items-center justify-between gap-2 px-3 sm:gap-3 sm:px-4 lg:px-6">
          <div className="flex items-center gap-3 min-w-0">
            <NavLink to="/" className="flex items-center gap-2 shrink-0" aria-label="Omerta Home">
              <img src={wordmarkSrc} alt="Omerta" className="h-7 w-auto sm:h-8" />
            </NavLink>
            {showDemoBadge && (
              <span title={t.app.demoBadgeTitle} className="hidden min-[400px]:inline-flex">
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
                  className="h-9 text-xs sm:text-sm font-semibold max-w-[104px] sm:max-w-[230px]"
                >
                  {workspaces.map((ws) => (
                    <option key={ws.id} value={ws.id}>
                      {ws.name}
                    </option>
                  ))}
                </Select>
              </div>
            )}

            {/* Global person filter (applies to every page) */}
            {persons.length > 0 && (
              <Select
                aria-label={t.nav.person}
                value={personFilter}
                onChange={(e) => setPersonFilter(e.target.value)}
                className={cn(
                  'h-9 text-xs sm:text-sm font-semibold max-w-[100px] sm:max-w-[180px]',
                  personFilter && 'border-primary/60 text-primary'
                )}
              >
                <option value="">{t.nav.allPersons}</option>
                {persons.map((p) => (
                  <option key={p.id} value={p.id}>
                    {p.name}
                  </option>
                ))}
              </Select>
            )}

            <div className="hidden sm:flex items-center gap-2">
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

            {/* Phones: language, theme and sign-out live in one menu */}
            <div className="sm:hidden">
              <ActionMenu
                label={t.app.menu}
                items={[
                  {
                    label: locale === 'de' ? 'English' : 'Deutsch',
                    icon: <Languages className="h-3.5 w-3.5" />,
                    onClick: () => setLocale(locale === 'de' ? 'en' : 'de'),
                  },
                  {
                    label: theme === 'dark' ? t.app.lightMode : t.app.darkMode,
                    icon: theme === 'dark' ? <Sun className="h-3.5 w-3.5" /> : <Moon className="h-3.5 w-3.5" />,
                    onClick: toggleTheme,
                  },
                  { label: t.app.logout, icon: <LogOut className="h-3.5 w-3.5" />, onClick: () => void logout() },
                ]}
              />
            </div>
          </div>
        </div>
      </header>

      <div className="mx-auto flex w-full max-w-[1440px] flex-1">
        {/* Desktop Sidebar */}
        <aside
          className={cn(
            'hidden lg:flex lg:shrink-0 lg:flex-col border-r border-border py-5 transition-[width] duration-200 motion-reduce:transition-none',
            rail ? 'lg:w-[68px] px-2' : 'lg:w-64 px-3'
          )}
        >
          <nav aria-label="Main navigation" className="space-y-1">
            {navItems.map((item) => {
              const Icon = item.icon;
              return (
                <NavLink
                  key={item.to}
                  to={item.to}
                  end={item.end}
                  title={rail ? item.label : undefined}
                  className={({ isActive }) => {
                    const active =
                      isActive ||
                      (item.matchPrefix ? window.location.pathname.startsWith(item.matchPrefix) : false);
                    return cn(
                      'flex items-center gap-3 rounded-md py-2.5 text-sm font-medium transition-colors',
                      rail ? 'justify-center px-0' : 'px-3',
                      active
                        ? 'bg-primary/15 text-primary border border-primary/25'
                        : 'text-muted-foreground hover:bg-muted hover:text-foreground border border-transparent'
                    );
                  }}
                >
                  <Icon className="h-4 w-4 shrink-0" />
                  <span className={rail ? 'sr-only' : undefined}>{item.label}</span>
                </NavLink>
              );
            })}
          </nav>

          <div className={cn('mt-auto pt-6 space-y-2', rail ? 'px-0' : 'px-3')}>
            {!rail && (
              <div className="rounded-lg border border-border bg-muted/40 p-3 text-xs text-muted-foreground">
                <p className="leading-relaxed break-all">{principal?.email}</p>
              </div>
            )}
            <button
              type="button"
              onClick={() => setSidebarMode(rail ? 'full' : 'rail')}
              className={cn(
                'flex w-full items-center gap-2 rounded-md py-2 text-xs font-medium text-muted-foreground hover:bg-muted hover:text-foreground',
                rail ? 'justify-center px-0' : 'px-3'
              )}
              aria-label={rail ? t.nav.expand : t.nav.collapse}
              title={rail ? t.nav.expand : t.nav.collapse}
            >
              {rail ? <PanelLeftOpen className="h-4 w-4" /> : <PanelLeftClose className="h-4 w-4" />}
              {!rail && <span>{t.nav.collapse}</span>}
            </button>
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

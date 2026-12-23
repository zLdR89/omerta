import { BrowserRouter, Navigate, Route, Routes, useLocation } from 'react-router-dom';
import { AuthProvider, useAuth } from './lib/auth';
import { I18nProvider, useI18n } from './i18n/context';
import { ThemeProvider } from './lib/theme';
import { Layout } from './components/Layout';
import { BrandSpinner } from './components/BrandSpinner';
import { AuthPage } from './pages/AuthPage';
import { DashboardPage } from './pages/DashboardPage';
import { TransactionsPage } from './pages/TransactionsPage';
import { ContractsPage } from './pages/ContractsPage';
import { PortfolioPage } from './pages/PortfolioPage';
import { AnalyticsPage } from './pages/AnalyticsPage';
import { ImportMergePage } from './pages/ImportMergePage';
import { SettingsPage } from './pages/SettingsPage';
import { ConnectionsTab } from './pages/settings/ConnectionsTab';
import { WorkspacesPersonsTab } from './pages/settings/WorkspacesPersonsTab';
import { PersonsTab } from './pages/settings/PersonsTab';
import { RulesCategoriesTab } from './pages/settings/RulesCategoriesTab';
import { NotificationsTab } from './pages/settings/NotificationsTab';
import { AIMCPTab } from './pages/settings/AIMCPTab';
import { DevicesTab } from './pages/settings/DevicesTab';
import { AccountTab } from './pages/settings/AccountTab';
import { MembersTab } from './pages/settings/MembersTab';
import { UsersTab } from './pages/settings/UsersTab';
import { ViewContractsPage, ViewOverviewPage, ViewTransactionsPage } from './pages/ViewPages';
import { InvitePage } from './pages/InvitePage';
import { ResetPage } from './pages/ResetPage';
import { useAccess } from './lib/access';

function AppRoutes() {
  const { loading, principal, activeView } = useAuth();
  const { t } = useI18n();
  const { manage, share } = useAccess();
  const { pathname } = useLocation();

  if (loading) {
    return (
      <div className="min-h-screen bg-background text-foreground flex flex-col items-center justify-center gap-4">
        <BrandSpinner size={52} />
        <div className="text-xs font-medium tracking-wider uppercase text-muted-foreground">{t.app.loading}</div>
      </div>
    );
  }

  // Links that work with or without a session.
  if (pathname === '/invite') return <InvitePage />;
  if (pathname === '/reset') return <ResetPage />;

  if (!principal) {
    return <AuthPage />;
  }

  // A combined view has its own, read-only pages; everything else belongs to a workspace.
  if (activeView) {
    return (
      <Routes>
        <Route element={<Layout />}>
          <Route path="/" element={<ViewOverviewPage key={activeView.id} view={activeView} />} />
          <Route path="/transactions" element={<ViewTransactionsPage key={activeView.id} view={activeView} />} />
          <Route path="/contracts" element={<ViewContractsPage key={activeView.id} view={activeView} />} />
          <Route path="*" element={<Navigate to="/" replace />} />
        </Route>
      </Routes>
    );
  }

  return (
    <Routes>
      <Route element={<Layout />}>
        <Route path="/" element={<DashboardPage />} />
        <Route path="/transactions" element={<TransactionsPage />} />
        <Route path="/contracts" element={<ContractsPage />} />
        {!share && <Route path="/portfolio" element={<PortfolioPage />} />}
        <Route path="/analytics" element={<AnalyticsPage />} />
        {manage && <Route path="/import" element={<ImportMergePage />} />}
        <Route path="/settings" element={<SettingsPage />}>
          <Route index element={<Navigate to="/settings/workspaces" replace />} />
          <Route path="workspaces" element={<WorkspacesPersonsTab />} />
          <Route path="notifications" element={<NotificationsTab />} />
          <Route path="ai" element={<AIMCPTab />} />
          <Route path="devices" element={<DevicesTab />} />
          <Route path="account" element={<AccountTab />} />
          {principal.role === 'admin' && <Route path="users" element={<UsersTab />} />}
          {!share && (
            <>
              <Route path="members" element={<MembersTab />} />
              <Route path="connections" element={<ConnectionsTab />} />
              <Route path="persons" element={<PersonsTab />} />
              <Route path="rules" element={<RulesCategoriesTab />} />
            </>
          )}
        </Route>
        <Route path="*" element={<Navigate to="/" replace />} />
      </Route>
    </Routes>
  );
}

export function App() {
  return (
    <ThemeProvider>
      <I18nProvider>
        <AuthProvider>
          <BrowserRouter>
            <AppRoutes />
          </BrowserRouter>
        </AuthProvider>
      </I18nProvider>
    </ThemeProvider>
  );
}

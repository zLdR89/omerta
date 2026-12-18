import { BrowserRouter, Navigate, Route, Routes } from 'react-router-dom';
import { AuthProvider, useAuth } from './lib/auth';
import { I18nProvider, useI18n } from './i18n/context';
import { ThemeProvider } from './lib/theme';
import { Layout } from './components/Layout';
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

function AppRoutes() {
  const { loading, principal } = useAuth();
  const { t } = useI18n();

  if (loading) {
    return (
      <div className="min-h-screen bg-background text-foreground flex items-center justify-center">
        <div className="text-sm font-medium text-muted-foreground">{t.app.loading}</div>
      </div>
    );
  }

  if (!principal) {
    return <AuthPage />;
  }

  return (
    <Routes>
      <Route element={<Layout />}>
        <Route path="/" element={<DashboardPage />} />
        <Route path="/transactions" element={<TransactionsPage />} />
        <Route path="/contracts" element={<ContractsPage />} />
        <Route path="/portfolio" element={<PortfolioPage />} />
        <Route path="/analytics" element={<AnalyticsPage />} />
        <Route path="/import" element={<ImportMergePage />} />
        <Route path="/settings" element={<SettingsPage />}>
          <Route index element={<Navigate to="/settings/workspaces" replace />} />
          <Route path="workspaces" element={<WorkspacesPersonsTab />} />
          <Route path="notifications" element={<NotificationsTab />} />
          <Route path="ai" element={<AIMCPTab />} />
          <Route path="connections" element={<ConnectionsTab />} />
          <Route path="persons" element={<PersonsTab />} />
          <Route path="rules" element={<RulesCategoriesTab />} />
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

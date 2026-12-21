import 'package:flutter_test/flutter_test.dart';
import 'package:omerta/api/generated/client.dart';

import '../support/fake_transport.dart';

/// Every captured demo response must decode with the generated client: this
/// catches drift between api/openapi.yaml and what the server really sends.
void main() {
  final transport = FakeTransport();
  final api = OmertaApi(transport);
  const ws = 'ws-demo';

  final calls = <String, Future<Object?> Function()>{
    'getMe': api.getMe,
    'getSystemStatus': api.getSystemStatus,
    'listWorkspaces': api.listWorkspaces,
    'listDevices': api.listDevices,
    'listAuditEvents': () => api.listAuditEvents(limit: 100),
    'listNotificationChannels': api.listNotificationChannels,
    'listFxRates': api.listFxRates,
    'listPersons': () => api.listPersons(ws),
    'listAccounts': () => api.listAccounts(ws),
    'listCategories': () => api.listCategories(ws),
    'listTransactions': () => api.listTransactions(ws, limit: 200),
    'listContracts': () => api.listContracts(ws),
    'listConnections': () => api.listConnections(ws),
    'listRules': () => api.listRules(ws),
    'listBudgets': () => api.listBudgets(ws),
    'getBudgetStatus': () => api.getBudgetStatus(ws),
    'listHoldings': () => api.listHoldings(ws),
    'getCashflowAnalytics': () => api.getCashflowAnalytics(ws, months: 12),
    'getCashflowForecast': () => api.getCashflowForecast(ws, horizonDays: 30),
    'getSpendingSummary': () => api.getSpendingSummary(ws),
    'getNetWorth': () => api.getNetWorth(ws, targetCurrency: 'EUR'),
    'listPriceIncreases': () => api.listPriceIncreases(ws),
    'listAccountMergeSuggestions': () => api.listAccountMergeSuggestions(ws),
  };

  for (final e in calls.entries) {
    test('decodes ${e.key}', () async {
      expect(await e.value(), isNotNull);
    });
  }

  test('the demo fixture has realistic content', () async {
    expect((await api.listTransactions(ws)).transactions, isNotEmpty);
    expect((await api.listContracts(ws)).contracts, isNotEmpty);
    expect((await api.listAccounts(ws)).accounts.length, greaterThan(1));
  });
}

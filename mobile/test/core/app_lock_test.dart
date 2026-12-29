import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:omerta/core/app_lock.dart';
import 'package:omerta/core/preferences.dart';
import 'package:omerta/core/session.dart';
import 'package:omerta/core/storage.dart';
import 'package:shared_preferences/shared_preferences.dart';

void main() {
  late MemorySecureStore store;
  late ProviderContainer container;
  var now = DateTime.utc(2026, 12, 18, 12);

  setUp(() async {
    SharedPreferences.setMockInitialValues({});
    store = MemorySecureStore();
    container = ProviderContainer(
      overrides: [
        secureStoreProvider.overrideWithValue(store),
        sharedPreferencesProvider.overrideWithValue(await SharedPreferences.getInstance()),
        initialSessionProvider.overrideWithValue(
          ServerSession(
            serverId: 's',
            baseUrl: Uri.parse('https://omerta.example.org'),
            token: 'omrd_test',
            deviceId: 'd',
            deviceName: 'Test',
          ),
        ),
      ],
    );
    container.read(appLockProvider.notifier).now = () => now;
  });

  tearDown(() => container.dispose());

  AppLockController ctl() => container.read(appLockProvider.notifier);

  test('PIN is stored salted and hashed, never in clear text', () async {
    await ctl().setPin('482913');
    expect(store.values.values.join(), isNot(contains('482913')));
    expect(await ctl().verifyPin('482913'), isTrue);
    expect(await ctl().verifyPin('000000'), isFalse);
  });

  test('same PIN gets a different salt each time', () async {
    await ctl().setPin('111111');
    final first = Map.of(store.values);
    await ctl().setPin('111111');
    expect(store.values, isNot(equals(first)));
  });

  test('locks after the configured time in background only', () async {
    await ctl().setPin('482913');
    ctl().onBackground();
    now = now.add(const Duration(seconds: 30));
    ctl().onForeground();
    expect(container.read(appLockProvider).locked, isFalse);
    ctl().onBackground();
    now = now.add(const Duration(minutes: 2));
    ctl().onForeground();
    expect(container.read(appLockProvider).locked, isTrue);
    expect(await ctl().unlockWithPin('482913'), isNull);
    expect(container.read(appLockProvider).locked, isFalse);
  });

  test('backs off after five wrong PINs and blocks correct PIN while waiting', () async {
    await ctl().setPin('482913');
    ctl().lockNow();
    for (var i = 0; i < 4; i++) {
      expect(await ctl().unlockWithPin('000000'), Duration.zero);
    }
    final wait = await ctl().unlockWithPin('000000');
    expect(wait, const Duration(seconds: 30));
    // Even the right PIN is refused during the back-off.
    expect(await ctl().unlockWithPin('482913'), isNotNull);
    expect(container.read(appLockProvider).locked, isTrue);
    now = now.add(const Duration(seconds: 31));
    expect(await ctl().unlockWithPin('482913'), isNull);
    expect(container.read(appLockProvider).failedAttempts, 0);
  });

  test('reset removes all lock material', () async {
    await ctl().setPin('482913');
    await ctl().setBiometricEnabled(true);
    await ctl().reset();
    expect(store.values, isEmpty);
    expect(container.read(appLockProvider).hasPin, isFalse);
  });

  test('a PIN without a connection is not carried into the next one', () async {
    await ctl().setPin('482913');
    await ctl().setBiometricEnabled(true);
    expect((await AppLockController.load(store, hasSession: true)).locked, isTrue);
    expect((await AppLockController.load(store, hasSession: false)).configured, isFalse);
    expect(store.values, isEmpty);
  });

  test("the phone's code replaces the PIN and survives a restart", () async {
    await ctl().setPin('482913');
    await ctl().setDeviceCode();
    expect(await ctl().verifyPin('482913'), isFalse);
    final loaded = await AppLockController.load(store, hasSession: true);
    expect(loaded.deviceCode, isTrue);
    expect(loaded.locked, isTrue);
  });
}

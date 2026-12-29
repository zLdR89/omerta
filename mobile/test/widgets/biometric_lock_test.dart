import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart' hide LockState;
import 'package:omerta/app/app.dart';
import 'package:omerta/app/router.dart';
import 'package:omerta/core/app_lock.dart';
import 'package:omerta/core/preferences.dart';
import 'package:omerta/core/session.dart';

import '../support/app_harness.dart';

class FakeGate implements BiometricGate {
  FakeGate(this.current, {this.accept = true, this.deviceCode = true});
  BiometricStatus current;
  bool accept;
  bool deviceCode;

  /// One entry per prompt: whether the phone's code was allowed.
  final prompts = <bool>[];

  /// What the system does with the app while the prompt is open.
  VoidCallback? whileOpen;

  @override
  Future<BiometricStatus> status() async => current;
  @override
  Future<bool> deviceCodeAvailable() async => deviceCode;
  @override
  Future<bool> authenticate(String reason, {bool allowDeviceCode = false}) async {
    prompts.add(allowDeviceCode);
    whileOpen?.call();
    return accept;
  }
}

ProviderContainer containerOf(WidgetTester tester) => ProviderScope.containerOf(tester.element(find.byType(OmertaApp)));

void main() {
  LockState state(WidgetTester t) => containerOf(t).read(appLockProvider);
  AppLockController lock(WidgetTester t) => containerOf(t).read(appLockProvider.notifier);

  void lifecycle(WidgetTester tester, List<AppLifecycleState> states) {
    for (final s in states) {
      tester.binding.handleAppLifecycleStateChanged(s);
    }
  }

  const leave = [AppLifecycleState.inactive, AppLifecycleState.hidden, AppLifecycleState.paused];
  const comeBack = [AppLifecycleState.hidden, AppLifecycleState.inactive, AppLifecycleState.resumed];

  Future<void> tap(WidgetTester tester, String text) async {
    await tester.ensureVisible(find.text(text).last);
    await tester.tap(find.text(text).last);
    await settle(tester);
  }

  Future<void> enterPin(WidgetTester tester, String pin) async {
    final fields = find.byType(TextField);
    await tester.enterText(fields.at(fields.evaluate().length - 2), pin);
    await tester.enterText(fields.last, pin);
  }

  Future<void> locked(WidgetTester tester, FakeGate gate, {bool pin = true}) async {
    await pumpOmerta(tester, demo: false, gate: gate);
    if (pin) {
      await lock(tester).setPin('482913');
      await lock(tester).setBiometricEnabled(true);
    } else {
      await lock(tester).setDeviceCode();
    }
    lock(tester).lockNow();
    await settle(tester);
  }

  group('lock screen', () {
    testWidgets('asks for biometrics first, without a tap', (tester) async {
      final gate = FakeGate(BiometricStatus.ready);
      await locked(tester, gate);
      expect(gate.prompts, [false]);
      expect(state(tester).locked, isFalse);
    });

    testWidgets('after a refused prompt the PIN is one tap away', (tester) async {
      await locked(tester, FakeGate(BiometricStatus.ready, accept: false));
      expect(find.text('Mit Biometrie entsperren'), findsOneWidget);
      expect(find.text('7'), findsNothing);
      await tap(tester, 'PIN verwenden');
      for (final d in '482913'.split('')) {
        await tester.tap(find.text(d).last);
        await tester.pump();
      }
      await settle(tester);
      expect(state(tester).locked, isFalse);
    });

    testWidgets('the PIN shows at once when the fingerprint was removed from the system', (tester) async {
      await locked(tester, FakeGate(BiometricStatus.notEnrolled, accept: false));
      expect(find.text('7'), findsOneWidget);
    });

    testWidgets("with the phone's code the system asks for both, there is no PIN pad", (tester) async {
      final gate = FakeGate(BiometricStatus.ready, accept: false);
      await locked(tester, gate, pin: false);
      expect(gate.prompts, [true]);
      expect(state(tester).locked, isTrue);
      expect(find.text('PIN verwenden'), findsNothing);
      gate.accept = true;
      await tap(tester, 'Entsperren');
      expect(state(tester).locked, isFalse);
    });

    testWidgets("a phone without a code stays locked and offers to unpair", (tester) async {
      await locked(tester, FakeGate(BiometricStatus.unsupported, accept: false, deviceCode: false), pin: false);
      expect(state(tester).locked, isTrue);
      await tap(tester, 'Gerät entkoppeln');
      expect(containerOf(tester).read(sessionProvider), isNotNull, reason: 'the first tap only asks');
    });
  });

  group('"lock immediately"', () {
    Future<FakeGate> immediately(WidgetTester tester, List<AppLifecycleState> during, {required bool pin}) async {
      final gate = FakeGate(BiometricStatus.ready);
      gate.whileOpen = () => lifecycle(tester, during);
      await pumpOmerta(tester, demo: false, gate: gate);
      await containerOf(tester).read(preferencesProvider.notifier).update((p) => p.copyWith(lockAfter: Duration.zero));
      pin ? await lock(tester).setPin('482913') : await lock(tester).setDeviceCode();
      await lock(tester).setBiometricEnabled(true);
      lock(tester).lockNow();
      await settle(tester);
      return gate;
    }

    testWidgets('the biometric prompt does not count as leaving', (tester) async {
      final gate = await immediately(tester, [AppLifecycleState.inactive], pin: true);
      lifecycle(tester, [AppLifecycleState.resumed]);
      await settle(tester);
      expect(gate.prompts, hasLength(1));
      expect(state(tester).locked, isFalse);

      gate
        ..accept = false
        ..whileOpen = null;
      lifecycle(tester, [...leave, ...comeBack]);
      await settle(tester);
      expect(state(tester).locked, isTrue, reason: 'leaving for real still locks');
    });

    testWidgets("the full-screen prompt for the phone's code does not either", (tester) async {
      for (final during in [
        leave,
        [...leave, ...comeBack],
      ]) {
        final gate = await immediately(tester, during, pin: false);
        if (during == leave) lifecycle(tester, comeBack);
        await settle(tester);
        expect(gate.prompts, hasLength(1));
        expect(state(tester).locked, isFalse);
        await tester.pumpWidget(const SizedBox());
      }
    });

    testWidgets('leaving during a prompt without confirming locks', (tester) async {
      final gate = await immediately(tester, [], pin: true);
      expect(state(tester).locked, isFalse);
      gate
        ..accept = false
        ..whileOpen = () => lifecycle(tester, leave);
      await lock(tester).confirm('something else');
      lifecycle(tester, comeBack);
      await settle(tester);
      expect(state(tester).locked, isTrue);
    });
  });

  group('setup', () {
    testWidgets("yes to biometrics, the phone's code as the second way", (tester) async {
      await pumpOmerta(tester, demo: false, hasPin: false, gate: FakeGate(BiometricStatus.ready));
      expect(find.byType(TextField), findsNothing);
      await tap(tester, 'Ja, nutzen');
      await tap(tester, 'Einrichtung abschließen');
      expect(state(tester).biometricEnabled, isTrue);
      expect(state(tester).deviceCode, isTrue);
      expect(find.byType(NavigationBar), findsOneWidget);
    });

    testWidgets('yes to biometrics, an own PIN as the second way', (tester) async {
      await pumpOmerta(tester, demo: false, hasPin: false, gate: FakeGate(BiometricStatus.ready));
      await tap(tester, 'Ja, nutzen');
      await tap(tester, 'Eigene PIN für Omerta');
      await enterPin(tester, '482913');
      await tap(tester, 'Einrichtung abschließen');
      expect(state(tester).biometricEnabled, isTrue);
      expect(state(tester).hasPin, isTrue);
      expect(state(tester).deviceCode, isFalse);
    });

    testWidgets('no to biometrics leaves only an own PIN', (tester) async {
      final gate = FakeGate(BiometricStatus.ready);
      await pumpOmerta(tester, demo: false, hasPin: false, gate: gate);
      await tap(tester, 'Nein, nur Code');
      expect(find.text('Sperrcode des Geräts'), findsNothing);
      await enterPin(tester, '482913');
      await tap(tester, 'Einrichtung abschließen');
      expect(gate.prompts, isEmpty);
      expect(state(tester).systemPrompt, isFalse);
      expect(state(tester).hasPin, isTrue);
    });

    testWidgets('a cancelled prompt is not taken for an answer', (tester) async {
      await pumpOmerta(tester, demo: false, hasPin: false, gate: FakeGate(BiometricStatus.ready, accept: false));
      await tap(tester, 'Ja, nutzen');
      expect(find.textContaining('Nicht bestätigt'), findsOneWidget);
      expect(find.text('Ja, nutzen'), findsOneWidget);
      expect(state(tester).configured, isFalse);
    });

    testWidgets('notices a fingerprint that is set up meanwhile', (tester) async {
      final gate = FakeGate(BiometricStatus.notEnrolled);
      await pumpOmerta(tester, demo: false, hasPin: false, gate: gate);
      expect(find.textContaining('Kein Fingerabdruck oder Gesicht eingerichtet'), findsOneWidget);
      gate.current = BiometricStatus.ready;
      lifecycle(tester, [AppLifecycleState.inactive, AppLifecycleState.resumed]);
      await settle(tester);
      expect(find.text('Ja, nutzen'), findsOneWidget);
    });
  });

  group('settings', () {
    Future<FakeGate> open(WidgetTester tester, {bool deviceCode = false, bool demo = false}) async {
      final gate = FakeGate(BiometricStatus.ready);
      await pumpOmerta(tester, demo: demo, gate: gate);
      if (!demo) deviceCode ? await lock(tester).setDeviceCode() : await lock(tester).setPin('482913');
      containerOf(tester).read(routerProvider).go('/more/security');
      await settle(tester);
      return gate;
    }

    Future<void> currentPin(WidgetTester tester) async {
      await tester.enterText(find.byType(TextField).last, '482913');
      await tap(tester, 'Bestätigen');
    }

    testWidgets('biometrics can be switched on and off later', (tester) async {
      await open(tester);
      await tap(tester, 'Mit Biometrie entsperren');
      expect(state(tester).biometricEnabled, isTrue);
      await tap(tester, 'Mit Biometrie entsperren');
      expect(state(tester).biometricEnabled, isFalse);
      expect(state(tester).hasPin, isTrue);
    });

    testWidgets("from an own PIN to the phone's code and back", (tester) async {
      await open(tester);
      await tap(tester, 'Zweiter Weg');
      await tap(tester, 'Sperrcode des Geräts');
      await currentPin(tester);
      expect(state(tester).deviceCode, isTrue);
      expect(state(tester).hasPin, isFalse);
      await tap(tester, 'Zweiter Weg');
      await tap(tester, 'Eigene PIN für Omerta');
      await enterPin(tester, '135790');
      await tap(tester, 'Bestätigen');
      expect(state(tester).deviceCode, isFalse);
      expect(state(tester).biometricEnabled, isTrue);
      expect(await lock(tester).verifyPin('135790'), isTrue);
    });

    testWidgets('a wrong PIN changes nothing', (tester) async {
      await open(tester);
      await tap(tester, 'Zweiter Weg');
      await tap(tester, 'Sperrcode des Geräts');
      await tester.enterText(find.byType(TextField).last, '000000');
      await tap(tester, 'Bestätigen');
      expect(state(tester).hasPin, isTrue);
      expect(state(tester).deviceCode, isFalse);
    });

    testWidgets("switching biometrics off with the phone's code asks for an own PIN", (tester) async {
      await open(tester, deviceCode: true);
      await tap(tester, 'Mit Biometrie entsperren');
      expect(find.textContaining('Ohne Biometrie brauchst du eine eigene PIN'), findsOneWidget);
      expect(state(tester).deviceCode, isTrue, reason: 'nothing changes before the PIN is set');
      await enterPin(tester, '135790');
      await tap(tester, 'Bestätigen');
      expect(state(tester).systemPrompt, isFalse);
      expect(state(tester).hasPin, isTrue);
    });

    testWidgets('the PIN can be changed', (tester) async {
      await open(tester);
      await tap(tester, 'PIN ändern');
      await currentPin(tester);
      await enterPin(tester, '135790');
      await tap(tester, 'Bestätigen');
      expect(await lock(tester).verifyPin('135790'), isTrue);
    });

    testWidgets('the demo has no lock until someone sets it up here', (tester) async {
      await open(tester, demo: true);
      await tap(tester, 'App-Sperre einrichten');
      await tap(tester, 'Ja, nutzen');
      await tap(tester, 'Einrichtung abschließen');
      expect(state(tester).deviceCode, isTrue);
      expect(find.text('Zweiter Weg'), findsOneWidget);
      expect(GoRouter.of(tester.element(find.text('Zweiter Weg'))).state.matchedLocation, '/more/security');
    });
  });
}

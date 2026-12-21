import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:omerta/core/api.dart';
import 'package:omerta/core/device_keys.dart';
import 'package:omerta/core/elevation.dart';
import 'package:omerta/core/pairing.dart';
import 'package:omerta/core/session.dart';
import 'package:omerta/core/storage.dart';

import '../support/fake_transport.dart';

class _Keys implements DeviceKeyService {
  _Keys(this.result);
  KeyOutcome<String> result;
  final signed = <String>[];
  @override
  Future<bool> isAvailable() async => true;
  @override
  Future<KeyOutcome<String>> createKey(String alias, {required String prompt}) async => const KeyOutcome.ok('spki');
  @override
  Future<KeyOutcome<String>> sign(String alias, String message, {required String prompt, String? cancel}) async {
    signed.add('$alias|$message');
    return result;
  }

  @override
  Future<void> deleteKey(String alias) async {}
}

void main() {
  final until = DateTime.utc(2026, 12, 18, 12, 5);
  late FakeTransport transport;
  late _Keys keys;
  late ProviderContainer c;
  Object? completedBody;

  setUp(() {
    completedBody = null;
    transport = FakeTransport({})
      ..handler = (method, path, body) {
        if (path == '/api/v1/devices/current/elevation/challenge') {
          return FakeTransport.json({
            'challenge': 'ch-1',
            'message': 'omerta-elevate:v1:dev-1:ch-1',
            'expires_at': '2026-12-18T12:01:00Z',
          }, status: 201);
        }
        if (path == '/api/v1/devices/current/elevation' && method == 'POST') {
          completedBody = body;
          return FakeTransport.json({'elevated_until': until.toIso8601String()});
        }
        return null;
      };
    keys = _Keys(const KeyOutcome.ok('c2lnbmF0dXJl'));
    c = ProviderContainer(
      overrides: [
        secureStoreProvider.overrideWithValue(MemorySecureStore()),
        deviceKeysProvider.overrideWithValue(keys),
        transportFactoryProvider.overrideWithValue((_, _) => transport),
        initialSessionProvider.overrideWithValue(
          ServerSession(
            serverId: 'srv',
            baseUrl: Uri.parse('https://omerta.example.org'),
            token: 'omrd_x',
            deviceId: 'dev-1',
            deviceName: 'Phone',
            hasBiometricKey: true,
          ),
        ),
      ],
    );
    c.read(elevationProvider.notifier).now = () => DateTime.utc(2026, 12, 18, 12);
  });

  tearDown(() => c.dispose());

  test('signs exactly the server message with the device key and stores the window', () async {
    final r = await c.read(elevationProvider.notifier).elevate(prompt: 'Confirm');
    expect(r, until);
    expect(keys.signed.single, 'omerta.elevation.srv|omerta-elevate:v1:dev-1:ch-1');
    expect(completedBody, {'challenge': 'ch-1', 'signature': 'c2lnbmF0dXJl'});
    expect(c.read(elevationProvider.notifier).isElevated, isTrue);
  });

  test('a cancelled biometric prompt does not call the server', () async {
    keys.result = const KeyOutcome.failed('user', cancelled: true);
    await expectLater(
      c.read(elevationProvider.notifier).elevate(prompt: 'Confirm'),
      throwsA(isA<ElevationException>().having((e) => e.reason, 'reason', ElevationFailure.cancelled)),
    );
    expect(completedBody, isNull);
    expect(c.read(elevationProvider.notifier).isElevated, isFalse);
  });

  test('expire clears the window after elevation_required', () async {
    await c.read(elevationProvider.notifier).elevate(prompt: 'Confirm');
    c.read(elevationProvider.notifier).expire();
    expect(c.read(elevationProvider.notifier).isElevated, isFalse);
  });
}

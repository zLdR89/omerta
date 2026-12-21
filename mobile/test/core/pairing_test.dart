import 'package:flutter_test/flutter_test.dart';
import 'package:omerta/core/pairing.dart';

void main() {
  group('normalizeServerUrl', () {
    test('requires https, strips trailing slash, adds scheme', () {
      expect(normalizeServerUrl('https://omerta.example.org/')!.toString(), 'https://omerta.example.org');
      expect(normalizeServerUrl('omerta.example.org')!.toString(), 'https://omerta.example.org');
      expect(normalizeServerUrl('http://omerta.example.org', allowInsecureLocal: true), isNull);
      expect(normalizeServerUrl(''), isNull);
    });

    test('allows plain http only for local development hosts', () {
      expect(normalizeServerUrl('http://10.0.2.2:8080', allowInsecureLocal: true), isNotNull);
      expect(normalizeServerUrl('http://localhost:8080', allowInsecureLocal: false), isNull);
    });
  });

  group('PairingLink.parse', () {
    test('reads server and secret from the QR deep link', () {
      final link = PairingLink.parse('omerta://pair?url=https%3A%2F%2Fomerta.example.org&secret=abc123');
      expect(link, isNotNull);
      expect(link!.server.host, 'omerta.example.org');
      expect(link.secret, 'abc123');
    });

    test('rejects other schemes, insecure servers and missing secrets', () {
      expect(PairingLink.parse('https://evil.example/pair?url=https://x.example&secret=a'), isNull);
      expect(PairingLink.parse('omerta://pair?url=http%3A%2F%2Fx.example&secret=a'), isNull);
      expect(PairingLink.parse('omerta://pair?url=https%3A%2F%2Fx.example'), isNull);
      expect(PairingLink.parse('not a link'), isNull);
    });
  });

  group('normalizePairingCode', () {
    test('is case and dash insensitive', () {
      expect(normalizePairingCode('7kq2-xm9d'), normalizePairingCode('7KQ2XM9D'));
      expect(normalizePairingCode(' 7KQ2 XM9D '), isNotNull);
    });

    test('rejects wrong lengths', () {
      expect(normalizePairingCode('7KQ2'), isNull);
      expect(normalizePairingCode(''), isNull);
    });
  });
}

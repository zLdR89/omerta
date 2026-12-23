import 'package:flutter_test/flutter_test.dart';
import 'package:omerta/app/router.dart';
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

  group('InviteLink.parse', () {
    test('reads the QR link of the server, also below a path', () {
      final link = InviteLink.parse('https://omerta.example.org/invite#s3cret');
      expect(link!.server.toString(), 'https://omerta.example.org');
      expect(link.secret, 's3cret');
      final sub = InviteLink.parse('https://example.org/omerta/invite#s3cret');
      expect(sub!.server.toString(), 'https://example.org/omerta');
    });

    test('reads the deep link of the invite page', () {
      final link = InviteLink.parse('omerta://invite?url=https%3A%2F%2Fomerta.example.org&secret=s3cret');
      expect(link!.server.host, 'omerta.example.org');
      expect(link.secret, 's3cret');
    });

    test('rejects insecure servers, missing secrets and other links', () {
      expect(InviteLink.parse('http://omerta.example.org/invite#s3cret'), isNull);
      expect(InviteLink.parse('https://omerta.example.org/invite'), isNull);
      expect(InviteLink.parse('https://omerta.example.org/reset#s3cret'), isNull);
      expect(InviteLink.parse('omerta://invite?url=http%3A%2F%2Fx.example&secret=a'), isNull);
      expect(InviteLink.parse('omerta://invite?secret=a'), isNull);
    });
  });

  test('a scanned code leads to pairing or to the invite', () {
    expect(
      setupLocationFor('omerta://pair?url=https%3A%2F%2Fomerta.example.org&secret=abc'),
      '/setup/code?url=https%3A%2F%2Fomerta.example.org&secret=abc',
    );
    expect(
      setupLocationFor('https://omerta.example.org/invite#abc'),
      '/setup/invite?url=https%3A%2F%2Fomerta.example.org&secret=abc',
    );
    expect(setupLocationFor('WIFI:S:guest;;'), isNull);
  });

  test('deep links of the system map to pages of the app', () {
    expect(
      mapDeepLink(Uri.parse('omerta://invite?url=https%3A%2F%2Fomerta.example.org&secret=abc')),
      '/invite?url=https%3A%2F%2Fomerta.example.org&secret=abc',
    );
    expect(mapDeepLink(Uri.parse('omerta://other?secret=abc')), isNull);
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

import 'package:flutter_test/flutter_test.dart';
import 'package:omerta/features/settings/openbankpay_sync.dart';

void main() {
  test('buildOpenbankPayRequestFromJson parses capture envelope', () {
    final req = buildOpenbankPayRequestFromJson(
      '{"source":"openbankpay-portal","card_last4":"4242","responses":[{"url":"/api/overview","body":{"currentBalance":-12.34}}]}',
      currency: 'EUR',
    );
    expect(req.cardLast4, '4242');
    expect(req.currency, 'EUR');
    expect(req.responses, hasLength(1));
    expect(req.payload, isNull);
  });

  test('buildOpenbankPayRequestFromJson wraps raw object and raw array', () {
    final objReq = buildOpenbankPayRequestFromJson('{"currentBalance":0,"limit":2000}', cardLast4: '9999');
    expect(objReq.cardLast4, '9999');
    expect(objReq.payload?['limit'], 2000);

    final arrReq = buildOpenbankPayRequestFromJson(
      '[{"bookingDate":"2026-12-18","amount":-9.99,"merchantName":"Shop"}]',
    );
    expect(arrReq.responses, hasLength(1));
    expect(arrReq.responses!.first['body'], isList);
  });
}

import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../api/generated/models.dart';
import '../api/transport.dart';
import 'api.dart';
import 'app_lock.dart';
import 'clock.dart';
import 'pairing.dart';
import 'session.dart';

enum ElevationFailure { noKey, cancelled, rejected, network }

class ElevationException implements Exception {
  ElevationException(this.reason, [this.detail]);
  final ElevationFailure reason;
  final String? detail;
  @override
  String toString() => 'ElevationException($reason, $detail)';
}

final elevationProvider = NotifierProvider<ElevationController, DateTime?>(ElevationController.new);

/// Short-lived admin elevation (ADR-0009): the server issues a challenge, the
/// biometric-bound hardware key signs it, the server grants 5 minutes.
class ElevationController extends Notifier<DateTime?> {
  DateTime Function() now = AppClock.now;

  @override
  DateTime? build() {
    ref.watch(sessionProvider);
    return null;
  }

  bool get isElevated {
    final until = state;
    return until != null && now().isBefore(until.subtract(const Duration(seconds: 5)));
  }

  Future<DateTime> elevate({required String prompt, String? cancel}) async {
    final session = ref.read(sessionProvider);
    final api = ref.read(apiProvider);
    if (session == null || api == null || !session.hasBiometricKey) throw ElevationException(ElevationFailure.noKey);
    final CreateElevationChallengeResponse challenge;
    try {
      challenge = await api.createElevationChallenge();
    } on NetworkException catch (e) {
      throw ElevationException(ElevationFailure.network, '$e');
    } on ApiException catch (e) {
      throw ElevationException(e.status == 409 ? ElevationFailure.noKey : ElevationFailure.rejected, e.message);
    }
    final keys = ref.read(deviceKeysProvider);
    final signed = await ref
        .read(appLockProvider.notifier)
        .duringPrompt(
          () => keys.sign(session.keyAlias, challenge.message, prompt: prompt, cancel: cancel),
          confirmed: (r) => r.ok,
        );
    if (!signed.ok) {
      throw ElevationException(signed.cancelled ? ElevationFailure.cancelled : ElevationFailure.rejected, signed.error);
    }
    try {
      final r = await api.completeElevation(
        body: CompleteElevationRequest(challenge: challenge.challenge, signature: signed.value!),
      );
      state = r.elevatedUntil;
      return r.elevatedUntil;
    } on ApiException catch (e) {
      throw ElevationException(ElevationFailure.rejected, e.message);
    } on NetworkException catch (e) {
      throw ElevationException(ElevationFailure.network, '$e');
    }
  }

  Future<void> drop() async {
    state = null;
    try {
      await ref.read(apiProvider)?.dropElevation();
    } catch (_) {}
  }

  /// Marks elevation as expired after the server answered `elevation_required`.
  void expire() => state = null;
}

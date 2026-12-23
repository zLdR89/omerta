import 'package:material_ui/material_ui.dart';

import '../../core/pairing.dart';
import '../../ui/common.dart';

String pairingErrorText(BuildContext context, PairingFailure e) {
  final l = context.l10n;
  return switch (e.kind) {
    PairingFailureKind.invalidServer => l.setupServerInvalid,
    PairingFailureKind.unreachable => l.setupUnreachable,
    PairingFailureKind.invalidCode => l.setupCodeRejected,
    PairingFailureKind.demoUnavailable => l.setupDemoUnavailable,
    PairingFailureKind.invalidInvite => l.joinInvalid,
    PairingFailureKind.wrongPassword => l.joinWrongPassword,
    PairingFailureKind.accountConflict => l.joinConflict,
    PairingFailureKind.unknown => e.detail ?? l.errorGeneric,
  };
}

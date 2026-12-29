import 'package:flutter/services.dart';
import 'package:material_ui/material_ui.dart';

import '../../theme/omerta_theme.dart';
import '../../ui/common.dart';

/// The second way next to biometrics: the phone's own code or a PIN only for Omerta.
class SecondWayChoice extends StatelessWidget {
  const SecondWayChoice({
    super.key,
    required this.deviceCode,
    required this.deviceCodeAvailable,
    required this.onChanged,
  });
  final bool deviceCode;
  final bool deviceCodeAvailable;
  final ValueChanged<bool> onChanged;

  @override
  Widget build(BuildContext context) {
    final l = context.l10n;
    Widget option({required bool value, required String title, required String hint, bool enabled = true}) => Semantics(
      inMutuallyExclusiveGroup: true,
      checked: deviceCode == value,
      child: ListTile(
        enabled: enabled,
        leading: Icon(
          deviceCode == value ? Icons.radio_button_checked_rounded : Icons.radio_button_off_rounded,
          color: deviceCode == value ? context.colors.primary : null,
        ),
        title: Text(title),
        subtitle: Text(hint),
        onTap: () => onChanged(value),
      ),
    );
    return Column(
      mainAxisSize: MainAxisSize.min,
      children: [
        option(
          value: true,
          title: l.lockDeviceCode,
          hint: deviceCodeAvailable ? l.lockDeviceCodeHint : l.lockDeviceCodeMissing,
          enabled: deviceCodeAvailable,
        ),
        option(value: false, title: l.lockOwnPin, hint: l.lockOwnPinHint),
      ],
    );
  }
}

/// Two fields for a new PIN. [PinFieldsState.submit] returns it, or null and shows what is wrong.
class PinFields extends StatefulWidget {
  const PinFields({super.key});
  @override
  State<PinFields> createState() => PinFieldsState();
}

class PinFieldsState extends State<PinFields> {
  final _pin = TextEditingController();
  final _confirm = TextEditingController();
  String? _error;

  @override
  void dispose() {
    _pin.dispose();
    _confirm.dispose();
    super.dispose();
  }

  String? submit() {
    final l = context.l10n;
    final error = !RegExp(r'^\d{6}$').hasMatch(_pin.text)
        ? l.securePinLength
        : _pin.text != _confirm.text
        ? l.securePinMismatch
        : null;
    setState(() => _error = error);
    return error == null ? _pin.text : null;
  }

  @override
  Widget build(BuildContext context) {
    final l = context.l10n;
    Widget field(TextEditingController c, String label) => TextField(
      controller: c,
      obscureText: true,
      keyboardType: TextInputType.number,
      maxLength: 6,
      inputFormatters: [FilteringTextInputFormatter.digitsOnly],
      style: dataStyle(context, size: 20).copyWith(letterSpacing: 8),
      decoration: InputDecoration(labelText: label, counterText: ''),
      onChanged: (_) => setState(() => _error = null),
    );
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      mainAxisSize: MainAxisSize.min,
      children: [
        field(_pin, l.securePin),
        const SizedBox(height: 12),
        field(_confirm, l.securePinConfirm),
        if (_error != null) LockError(_error!),
      ],
    );
  }
}

class LockError extends StatelessWidget {
  const LockError(this.message, {super.key});
  final String message;
  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.only(top: 8),
    child: Text(
      message,
      style: TextStyle(color: context.tokens.critical, fontWeight: FontWeight.w600),
    ),
  );
}

/// Asks for a new PIN; null when dismissed.
Future<String?> showPinSheet(BuildContext context, {String? message}) {
  final fields = GlobalKey<PinFieldsState>();
  return showModalBottomSheet<String>(
    context: context,
    useRootNavigator: true,
    useSafeArea: true,
    showDragHandle: true,
    isScrollControlled: true,
    builder: (ctx) => Padding(
      padding: EdgeInsets.fromLTRB(20, 0, 20, 20 + MediaQuery.viewInsetsOf(ctx).bottom),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Text(ctx.l10n.lockOwnPin, style: ctx.text.titleLarge),
          if (message != null) ...[const SizedBox(height: 8), Text(message)],
          const SizedBox(height: 16),
          PinFields(key: fields),
          const SizedBox(height: 20),
          FilledButton(
            onPressed: () {
              final pin = fields.currentState?.submit();
              if (pin != null) Navigator.pop(ctx, pin);
            },
            child: Text(ctx.l10n.confirm),
          ),
        ],
      ),
    ),
  );
}

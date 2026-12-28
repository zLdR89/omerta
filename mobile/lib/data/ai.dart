import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../api/transport.dart';
import '../theme/omerta_theme.dart';
import '../ui/common.dart';
import 'providers.dart';
import 'views.dart';

/// Whether an AI function can be used here: the server has a provider and the workspace has
/// not switched the function off. The server checks both again.
bool _aiOn(Ref ref, String? Function() choice) =>
    ref.watch(systemStatusProvider).value?.aiEnabled == true &&
    ref.watch(activeViewProvider) == null &&
    !ref.watch(accessProvider).isShare &&
    choice() != 'off';

final aiCategoriesProvider = Provider<bool>(
  (ref) => _aiOn(ref, () => ref.watch(activeWorkspaceProvider)?.aiCategories) && ref.watch(accessProvider).edit,
);

final aiQuestionsProvider = Provider<bool>((ref) => _aiOn(ref, () => ref.watch(activeWorkspaceProvider)?.aiQuestions));

/// The server explains AI failures (502) and refused settings in words worth showing.
String aiError(BuildContext context, Object e) =>
    e is ApiException && !e.needsElevation && e.message.isNotEmpty ? e.message : describeError(context, e);

class AiErrorText extends StatelessWidget {
  const AiErrorText(this.text, {super.key});
  final String text;
  @override
  Widget build(BuildContext context) => Semantics(
    liveRegion: true,
    child: Text(text, style: context.text.bodySmall?.copyWith(color: context.tokens.critical)),
  );
}

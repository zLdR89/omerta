import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:omerta/theme/omerta_theme.dart';
import 'package:omerta/ui/bits.dart';

void main() {
  testWidgets('progress meter fill has the full height and the given width share', (tester) async {
    await tester.pumpWidget(
      MaterialApp(
        theme: OmertaTheme.dark(),
        home: const Center(child: SizedBox(width: 200, child: ProgressMeter(value: 0.25, height: 8))),
      ),
    );
    final fill = tester.getSize(
      find.descendant(of: find.byType(FractionallySizedBox), matching: find.byType(DecoratedBox)),
    );
    expect(fill, const Size(50, 8));
  });
}

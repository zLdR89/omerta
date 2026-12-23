import 'package:flutter_test/flutter_test.dart';
import 'package:omerta/api/generated/models.dart';
import 'package:omerta/data/access.dart';

Workspace _ws(String? role) => Workspace(
  id: 'w',
  name: 'Home',
  kind: 'personal',
  defaultCurrency: 'EUR',
  createdAt: DateTime.utc(2026),
  role: role,
);

SharedEntry _share(String access, List<String> edit) => SharedEntry(
  id: 's',
  sharedBy: 'Sam',
  access: access,
  defaultCurrency: 'EUR',
  accountIds: const ['a', 'b'],
  editAccountIds: edit,
);

void main() {
  test('roles: owner manages, editor edits, viewer reads', () {
    final owner = Access.of(_ws('owner')), editor = Access.of(_ws('editor')), viewer = Access.of(_ws('viewer'));
    expect([owner.manage, owner.edit, owner.readOnly], [true, true, false]);
    expect([editor.manage, editor.edit, editor.readOnly], [false, true, false]);
    expect([viewer.manage, viewer.edit, viewer.readOnly], [false, false, true]);
    expect(viewer.editBooking('a'), isFalse);
  });

  test('a server without roles has one owner', () => expect(Access.of(_ws(null)).manage, isTrue));

  test('shares never manage and edit bookings only on accounts shared for editing', () {
    final view = Access.of(_ws('viewer'), _share('view', const []));
    expect([view.manage, view.edit, view.readOnly, view.editBooking('a')], [false, false, true, false]);
    final edit = Access.of(_ws('owner'), _share('edit', const ['a']));
    expect([edit.manage, edit.edit, edit.readOnly], [false, false, false]);
    expect([edit.editBooking('a'), edit.editBooking('b')], [true, false]);
  });
}

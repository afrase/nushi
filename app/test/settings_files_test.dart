// Settings › Appearance's Files and Changes groups (ADR 0166): the Files
// pane's options and how changes show, each a setting of the file with
// its row; the row, the pane's ⋯ and a hand edit all change the one pref.
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/controls/controls.dart' show Segmented;
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/files/view_options.dart' show treeSideChoice;
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/main.dart';
import 'package:nushi/settings/settings.dart';
import 'package:nushi/settings/settings_file.dart' show settingsWriteAfter;
import 'package:nushi/settings/settings_rows.dart';

import 'fake_daemon.dart';
import 'harness.dart';
import 'settings_harness.dart';

/// The segments of setting [id]'s row.
Finder _segments(String id) => find.byKey(ValueKey('setting-segments $id'));

/// The value [id]'s segments show.
Object? _shown(WidgetTester tester, String id) =>
    tester.widget<Segmented<Object?>>(_segments(id)).value;

/// The switch of the row labelled [label].
SettingsSwitch _switch(WidgetTester tester, String label) =>
    tester.widget<SettingsSwitch>(
      find.descendant(
        of: find.widgetWithText(SettingsRow, label),
        matching: find.byType(SettingsSwitch),
      ),
    );

Future<void> _tap(WidgetTester tester, Finder f) async {
  await tester.ensureVisible(f);
  await tester.pumpAndSettle();
  await tester.tap(f);
  await tester.pumpAndSettle();
}

void main() {
  setUpAll(loadFonts);

  testWidgets('a hand edit of each applies at once, and its row shows it', (
    tester,
  ) async {
    settingsMoved.value = true;
    final fake = settingsFake();
    final d = await fake.connect(tester);
    await pumpSettings(
      tester,
      d,
      SettingsSection.appearance,
      size: const Size(1000, 3000),
    );
    expect(_shown(tester, 'files.tabSize'), 4);
    expect(_shown(tester, 'files.treePosition'), TreeSide.automatic);
    expect(_shown(tester, 'changes.unifiedDiffs'), isFalse);

    fake.settingsValues
      ..['files.tabSize'] = '8'
      ..['files.indentGuides'] = 'false'
      ..['files.scrollPastEnd'] = 'true'
      ..['files.previewTabs'] = 'false'
      ..['files.treePosition'] = '"left"'
      ..['changes.unifiedDiffs'] = 'true'
      ..['changes.flatList'] = 'true';
    fake.settingsChanged();
    await tester.pumpAndSettle();
    expect(tabSize.value, 8);
    expect(indentGuides.value, isFalse);
    expect(scrollPastEnd.value, isTrue);
    expect(previewTabs.value, isFalse);
    expect(filesTreeSide.value, TreeSide.left);
    expect(diffUnified.value, isTrue);
    expect(changesFlat.value, isTrue);
    expect(_shown(tester, 'files.tabSize'), 8);
    expect(_shown(tester, 'files.treePosition'), TreeSide.left);
    expect(_shown(tester, 'changes.unifiedDiffs'), isTrue);
    expect(_shown(tester, 'changes.flatList'), isTrue);
    expect(_switch(tester, 'Indent guides').value, isFalse);
    expect(_switch(tester, 'Scroll past end').value, isTrue);
    expect(_switch(tester, 'Preview tabs').value, isFalse);
    for (final id in [
      'files.tabSize',
      'files.indentGuides',
      'files.scrollPastEnd',
      'files.previewTabs',
      'files.treePosition',
      'changes.unifiedDiffs',
      'changes.flatList',
    ]) {
      expect(
        find.byKey(ValueKey('setting-changed $id')),
        findsOneWidget,
        reason: id,
      );
    }
    expect(fake.settingsEdits, isEmpty, reason: 'no echo is written back');

    // Taken out, each is its default again.
    fake.settingsValues.clear();
    fake.settingsChanged();
    await tester.pumpAndSettle();
    expect(tabSize.value, 4);
    expect(filesTreeSide.value, TreeSide.automatic);
    expect(diffUnified.value, isFalse);
    expect(_shown(tester, 'files.tabSize'), 4);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a row sets the pref the pane and the Changes bar show, and '
      'the file gets it', (tester) async {
    settingsMoved.value = true;
    final fake = settingsFake();
    final d = await fake.connect(tester);
    await pumpSettings(
      tester,
      d,
      SettingsSection.appearance,
      size: const Size(1000, 3000),
    );
    await _tap(
      tester,
      find.descendant(of: _segments('files.tabSize'), matching: find.text('2')),
    );
    await _tap(
      tester,
      find.descendant(
        of: _segments('files.treePosition'),
        matching: find.text('Right'),
      ),
    );
    await _tap(
      tester,
      find.descendant(
        of: _segments('changes.unifiedDiffs'),
        matching: find.text('Unified'),
      ),
    );
    await _tap(
      tester,
      find.descendant(
        of: find.widgetWithText(SettingsRow, 'Scroll past end'),
        matching: find.byType(SettingsSwitch),
      ),
    );
    expect(tabSize.value, 2);
    expect(filesTreeSide.value, TreeSide.right);
    expect(diffUnified.value, isTrue);
    expect(scrollPastEnd.value, isTrue);
    await tester.pump(settingsWriteAfter);
    await tester.pumpAndSettle();
    expect(fake.settingsValues, {
      'files.tabSize': '2',
      'files.scrollPastEnd': 'true',
      'files.treePosition': '"right"',
      'changes.unifiedDiffs': 'true',
    });

    // The pane's ⋯ and the Changes bar change the same prefs: the rows
    // follow.
    tabSize.value = 8;
    changesFlat.value = true;
    await tester.pumpAndSettle();
    expect(_shown(tester, 'files.tabSize'), 8);
    expect(_shown(tester, 'changes.flatList'), isTrue);
    await closeView(tester, d);
  }, variant: onMac);

  for (final (size, w) in [
    (const Size(1700, 1000), 1700),
    (const Size(720, 900), 720),
  ]) {
    for (final b in renderThemes) {
      testWidgets('the Files and Changes groups, $w, ${b.name}', (
        tester,
      ) async {
        settingsMoved.value = true;
        final fake = settingsFake();
        fake.settingsValues['files.tabSize'] = '2';
        final d = await pumpSettingsApp(
          tester,
          fake,
          SettingsSection.appearance,
          size: size,
          brightness: b,
        );
        await tester.scrollUntilVisible(
          find.text('Changed files'),
          200,
          scrollable: find
              .descendant(
                of: find.byType(SettingsPage),
                matching: find.byType(Scrollable),
              )
              .first,
        );
        await tester.pumpAndSettle();
        expect(tester.takeException(), isNull);
        expectTextInside(tester, size.width);
        // The tree's row has no empty line between its label and its
        // words: narrow, its segments go under them.
        final label = tester.getRect(find.text(treeSideChoice.label));
        final words = tester.getRect(
          find.text('Automatic puts the tree opposite the chat.'),
        );
        expect(words.top - label.bottom, lessThan(4));
        await render(
          tester,
          find.byType(NushiApp),
          'settings_files_changes_${w}_${b.name}',
        );
        d.dispose();
      }, variant: onMac);
    }
  }
}

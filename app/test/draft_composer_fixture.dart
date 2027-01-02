import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/composer/draft_composer.dart';
import 'package:nushi/composer/local_drafts.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart' show ImageData;

import 'harness.dart';

/// The box's text field.
final Finder draftField = find.descendant(
  of: find.byType(DraftComposer),
  matching: find.byType(TextField),
);

/// The field that stays mounted above [DraftPane] when the view changes.
const besideField = Key('beside');

/// Switches between drafts and another view. A separate field stands in
/// for sidebar search so tests can check which field has focus.
class DraftPane {
  new(this._tester, {this.daemon});

  final WidgetTester _tester;

  /// Reads the model and effort options; without one there are no menus.
  final Daemon? daemon;
  final _shown = ValueNotifier<LocalDraft?>(null);

  Future<void> open(Size size) async {
    viewport(_tester, size);
    await _tester.pumpWidget(
      themed(
        Column(
          children: [
            const SizedBox(height: 50, child: TextField(key: besideField)),
            Expanded(
              child: ValueListenableBuilder(
                valueListenable: _shown,
                builder: (context, local, _) => local == null
                    ? const Text('Another view')
                    : DraftComposer(local, daemon: daemon),
              ),
            ),
          ],
        ),
      ),
    );
  }

  /// Set [ask] to false to show [local] without requesting focus explicitly.
  Future<void> show(LocalDraft local, {bool ask = true}) async {
    if (ask) local.draft.askFocus();
    _shown.value = local;
    await _tester.pump();
    await _tester.pump();
  }

  Future<void> leave() async {
    _shown.value = null;
    await _tester.pump();
  }
}

Future<DraftPane> draftPane(
  WidgetTester tester, [
  Size size = const Size(1200, 800),
]) async {
  final pane = DraftPane(tester);
  await pane.open(size);
  return pane;
}

/// Creates drafts in an isolated store without autosave.
LocalDraft Function() unsavedDrafts() => LocalDrafts(tempDir('dc').path).create;

EditableTextState draftEditable(WidgetTester tester) => tester.state(
  find.descendant(of: draftField, matching: find.byType(EditableText)),
);

bool draftFocused(WidgetTester tester) =>
    draftEditable(tester).widget.focusNode.hasPrimaryFocus;

bool besideFocused(WidgetTester tester) => tester
    .state<EditableTextState>(
      find.descendant(
        of: find.byKey(besideField),
        matching: find.byType(EditableText),
      ),
    )
    .widget
    .focusNode
    .hasPrimaryFocus;

/// Saves a draft with [images], deletes [lost] image files, then restores
/// the draft from [data] as a fresh app launch would.
LocalDraft restored(
  Directory data,
  List<ImageData> images, {
  required int lost,
}) {
  final store = LocalDrafts(data.path);
  final saved = store.create()..draft.images.value = images;
  store.save(saved);
  final kept = Directory('${data.path}/local-drafts/${saved.id}/drafts');
  final files = kept.listSync()..sort((a, b) => a.path.compareTo(b.path));
  for (final f in files.take(lost)) {
    f.deleteSync();
  }
  return LocalDrafts(data.path).load().drafts.single;
}

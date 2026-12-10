import 'package:nushi/controls/widgets.dart';
import 'package:nushi/editor/edit_bar.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/run_state.dart';
import 'package:nushi/settings/settings_json.dart';
import 'package:nushi/theme/theme.dart';

// What the settings file's view asks or offers when its unsaved edits
// meet a move away, a quit or a change on disk: neither the edits nor
// the file's change is dropped until the user picks (ADR 0166), in the
// Files pane editor's words (Changed on disk: Compare, Overwrite with
// mine, Use theirs).

/// What the leave dialog was answered.
enum _Leave { saved, discard }

/// Asks, while [json] has unsaved edits, whether to save them before the
/// view is left (Settings shut, another section, the Settings segment) or
/// the app quits ([quitting]), as VS Code asks as a changed editor closes:
/// Save, Discard (the file as it is on disk taken back, unless quitting),
/// or Cancel. Save runs in the dialog, its words saying so, and the dialog
/// stays on a refusal, the toast saying why; with the file changed on
/// disk it reads Overwrite with mine, as the bar's. True to go on: saved,
/// or dropped. Asked once at a time: a quit while it asks (⌘Q over Esc's
/// question) waits on the same answer, not a second question over it.
Future<bool> askToLeave(
  BuildContext context,
  SettingsJson json, {
  bool quitting = false,
}) {
  if (!json.unsaved) return Future.value(true);
  return _asking.value ??= _ask(
    context,
    json,
    quitting: quitting,
  ).whenComplete(() => _asking.value = null);
}

/// The question [askToLeave] shows, until it's answered.
final ValueNotifier<Future<bool>?> _asking = runValue(null);

Future<bool> _ask(
  BuildContext context,
  SettingsJson json, {
  required bool quitting,
}) async {
  final over = json.changedOnDisk;
  final pick = await showDialog<_Leave>(
    context: context,
    builder: (context) => nushiDialog(
      'Save your changes to settings.json?',
      Text(
        over
            ? "It changed on disk too. Your changes are lost if you don't "
                  'save them.'
            : "They're lost if you don't save them.",
      ),
      [
        Button(label: 'Cancel', onPressed: () => Navigator.pop(context)),
        Button(
          key: const ValueKey('settings-json-discard'),
          label: 'Discard',
          kind: ButtonKind.destructive,
          onPressed: () => Navigator.pop(context, _Leave.discard),
        ),
        Button(
          key: const ValueKey('settings-json-leave-save'),
          label: over ? 'Overwrite with mine' : 'Save',
          runningLabel: 'Saving…',
          kind: ButtonKind.primary,
          autofocus: true,
          onPressed: () async {
            await (over ? json.overwrite() : json.save());
            if (context.mounted && !json.unsaved) {
              Navigator.pop(context, _Leave.saved);
            }
          },
        ),
      ],
    ),
  );
  switch (pick) {
    case _Leave.saved:
      return true;
    case _Leave.discard:
      if (!quitting) await json.useTheirs();
      return true;
    case null:
      return false;
  }
}

/// Says the file changed on disk while the editor has unsaved edits (a
/// row's change, another editor's save), as the Files pane's editor
/// says it, with what to do: Compare the two, Overwrite with mine (saved
/// over what Compare showed) or Use theirs (the edits dropped).
class ChangedOnDiskBar extends StatelessWidget {
  const new({required this.json, super.key});

  final SettingsJson json;

  @override
  Widget build(BuildContext context) => EditBar(
    key: const ValueKey('settings-json-changed'),
    dot: NushiTheme.of(context).t.needs,
    text: 'Changed on disk',
    actions: [
      ('Compare', () => compareWithDisk(context, json)),
      ('Overwrite with mine', json.overwrite),
      ('Use theirs', json.useTheirs),
    ],
  );
}

/// Shows the file as it is on disk beside the editor's text, as a diff:
/// the disk's on the left, the unsaved text on the right. What it shows
/// is what Overwrite with mine then writes over.
Future<void> compareWithDisk(BuildContext context, SettingsJson json) async {
  final disk = await json.diskText();
  if (!context.mounted) return;
  compareTexts(
    context,
    name: 'settings.json',
    path: 'settings.json',
    disk: disk,
    mine: json.text,
  );
}

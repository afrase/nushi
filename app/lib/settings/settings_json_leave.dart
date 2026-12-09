import 'package:nushi/changes/diff_box.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart' show FileChange;
import 'package:nushi/settings/settings_json.dart';
import 'package:nushi/theme/theme.dart';

// What the settings file's view asks or offers when its unsaved edits
// meet a move away or a change on disk: neither the edits nor the file's
// change is dropped until the user picks (ADR 0166).

/// What the leave dialog was answered.
enum _Leave { save, discard }

/// Asks, while [json] has unsaved edits, whether to save them before the
/// view is left (Settings shut, another section, Show rows), as VS Code
/// asks as a changed editor closes: Save, Discard (the file as it is on
/// disk taken back), or Cancel. True to go on: saved, or dropped; a
/// save the file refused (changed on disk since) stays, its bar saying
/// so.
Future<bool> askToLeave(BuildContext context, SettingsJson json) async {
  if (!json.unsaved) return true;
  final pick = await showDialog<_Leave>(
    context: context,
    builder: (context) => nushiDialog(
      'Save your changes to settings.json?',
      const Text("They're lost if you don't save them."),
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
          label: 'Save',
          kind: ButtonKind.primary,
          autofocus: true,
          onPressed: () => Navigator.pop(context, _Leave.save),
        ),
      ],
    ),
  );
  switch (pick) {
    case _Leave.save:
      try {
        await json.save();
      } on Object catch (e) {
        if (context.mounted) showFailure(Toasts.maybeOf(context), errorText(e));
        return false;
      }
      return !json.unsaved;
    case _Leave.discard:
      await json.takeTheirs();
      return true;
    case null:
      return false;
  }
}

/// Says the file changed on disk while the editor has unsaved edits (a
/// row's change, another editor's save), with what to do: **Compare**
/// the two, **Take theirs** (the edits dropped) or **Keep mine** (saved
/// over it). Amber, as a problem that waits on the user.
class ChangedOnDiskBar extends StatelessWidget {
  const new({required this.json, super.key});

  final SettingsJson json;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final buttons = Wrap(
      spacing: 8,
      runSpacing: 6,
      children: [
        Button(
          key: const ValueKey('settings-json-compare'),
          label: 'Compare',
          onPressed: () => compareWithDisk(context, json),
        ),
        Button(
          key: const ValueKey('settings-json-theirs'),
          label: 'Take theirs',
          runningLabel: 'Reading…',
          onPressed: json.takeTheirs,
        ),
        Button(
          key: const ValueKey('settings-json-mine'),
          label: 'Keep mine',
          runningLabel: 'Saving…',
          kind: ButtonKind.primary,
          onPressed: json.keepMine,
        ),
      ],
    );
    final words = Row(
      spacing: 8,
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Icon(Icons.warning_amber_rounded, size: 16, color: t.needs),
        Expanded(
          child: Text(
            'settings.json changed on disk since you opened it, and your '
            'changes here are unsaved.',
            style: theme.ui(t.needs, size: 12),
          ),
        ),
      ],
    );
    return Container(
      key: const ValueKey('settings-json-changed'),
      padding: const EdgeInsets.all(10),
      decoration: BoxDecoration(
        color: t.needsSoft,
        borderRadius: BorderRadius.circular(NushiTheme.control),
      ),
      child: LayoutBuilder(
        builder: (context, box) => box.maxWidth >= 620
            ? Row(
                spacing: 12,
                children: [
                  Expanded(child: words),
                  buttons,
                ],
              )
            : Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                spacing: 8,
                children: [words, buttons],
              ),
      ),
    );
  }
}

/// Shows the file as it is on disk beside the editor's text, as a diff:
/// the disk's on the left, the unsaved text on the right.
Future<void> compareWithDisk(BuildContext context, SettingsJson json) async {
  final disk = await json.diskText();
  if (!context.mounted) return;
  final size = MediaQuery.sizeOf(context);
  await showDialog<void>(
    context: context,
    builder: (context) => nushiDialog(
      'settings.json on disk and yours',
      SizedBox(
        height: (size.height * 0.6).clamp(200, 560),
        child: DiffBox(
          FileChange(path: 'settings.json', oldText: disk, newText: json.text),
          fit: false,
          sunk: true,
        ),
      ),
      [
        Button(
          label: 'Close',
          kind: ButtonKind.primary,
          autofocus: true,
          onPressed: () => Navigator.pop(context),
        ),
      ],
      width: (size.width * 0.7).clamp(320, 900),
    ),
  );
}

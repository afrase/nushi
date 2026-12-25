import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/motion/disclosure.dart';
import 'package:nushi/settings/settings_rows.dart';
import 'package:nushi/theme/theme.dart';

/// The user's own instructions for the assistant, in its home: they come
/// after Nushi's in the AGENTS.md each roll writes, and win (spec 4.4).
const soulFile = 'SOUL.md';

/// Settings › Assistant › Instructions (spec 4.4): Nushi's own part of
/// the home's AGENTS.md, folded and read only (the user can't replace
/// it: the endless chat depends on it, and Nushi improves it between
/// versions), and Edit your instructions, which opens SOUL.md, where the
/// user changes any behaviour.
class AssistantInstructions extends StatefulWidget {
  const new({required this.daemon, required this.instructions, super.key});

  final Daemon daemon;

  /// Nushi's part, as GetAssistant last said it.
  final String instructions;

  @override
  State<AssistantInstructions> createState() => _AssistantInstructionsState();
}

class _AssistantInstructionsState extends State<AssistantInstructions> {
  bool _open = false;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final text = widget.instructions.trimRight();
    return SettingsGroup(
      title: 'Instructions',
      about:
          'The assistant reads your instructions last. They take priority '
          'over Nushi’s instructions.',
      children: [
        Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            SettingsRow(
              "Nushi's instructions",
              description: 'Read only. Nushi updates them with the app.',
              control: Button(
                key: const ValueKey('assistant-instructions-fold'),
                label: _open ? 'Hide' : 'Show',
                roomFor: const ['Show', 'Hide'],
                onPressed: text.isEmpty
                    ? null
                    : () => setState(() => _open = !_open),
              ),
            ),
            Disclosure(
              open: _open,
              child: Padding(
                padding: const EdgeInsets.fromLTRB(14, 0, 14, 12),
                child: Container(
                  key: const ValueKey('assistant-instructions-text'),
                  padding: const EdgeInsets.all(12),
                  decoration: BoxDecoration(
                    color: t.codeBlock,
                    borderRadius: BorderRadius.circular(NushiTheme.control),
                  ),
                  child: SelectableText(
                    text,
                    style: theme.code(t.text, size: 12),
                  ),
                ),
              ),
            ),
          ],
        ),
        SettingsRow(
          'Your instructions',
          description: 'Edit $soulFile in the assistant’s home.',
          stackBelow: 420,
          control: Button(
            key: const ValueKey('assistant-edit-soul'),
            label: 'Edit your instructions',
            onPressed: () => editAssistantInstructions(widget.daemon),
          ),
        ),
      ],
    );
  }
}

/// Opens [soulFile] in the Assistant place's Files pane, as its source to
/// edit (a Markdown file shows rendered at first); Settings closes, as
/// for anything that goes elsewhere.
void editAssistantInstructions(Daemon daemon) {
  final chat = daemon.assistantChat;
  if (chat == null) return;
  daemon.go(assistantPlaceNow(daemon));
  chat.openInFiles(soulFile);
  if (chat.files.shown.value case final tab?) {
    chat.files.showSource(tab.path, on: true);
  }
}

/// The assistant's place as it shows, else on Today: where Settings'
/// ways into its home go.
AssistantPlace assistantPlaceNow(Daemon daemon) => switch (daemon.place) {
  final AssistantPlace p => p,
  _ => const AssistantPlace(AssistantPage.today),
};

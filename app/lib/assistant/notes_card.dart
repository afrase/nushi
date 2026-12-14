import 'package:flutter/rendering.dart' show OverflowBoxFit;
import 'package:nushi/assistant/notes.dart';
import 'package:nushi/chats/chat.dart';
import 'package:nushi/chats/panel_widgets.dart';
import 'package:nushi/controls/skeleton.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/files/files_pane.dart' show showInFiles;
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/preview/preview.dart';
import 'package:nushi/text/clock.dart';
import 'package:nushi/text/plain_text.dart';
import 'package:nushi/theme/theme.dart';

/// What Notes says while the assistant has written none.
const noNotesYet =
    'Notes the assistant writes for you show here, '
    'such as notes for a meeting or a page that tracks something. '
    'Ask it for one.';

/// Today's Notes (ADR 0168's amendment of 2026-12-14): the documents the
/// assistant wrote for the user in its home's `notes/`, newest change
/// first, [notesShown] of them, each its kind's mark, its title (else its
/// file's name) and when it changed; a click opens it in the Files pane
/// beside the chat (Markdown rendered, a page in the preview's web view),
/// and past those, "All N in Files" shows `notes/` in the Files tree.
/// Skeleton rows until listed, its failure in words, and with none a line
/// saying they show here. Null for a daemon below [assistantNotesApi]
/// and on the phone, and Today's column leaves it out.
PanelWidget? notesCard(NotesWatch? watch, ChatState chat, Daemon daemon) {
  if (watch == null || daemon.remote || !daemon.hasAssistantNotes) {
    return null;
  }
  const title = 'Notes';
  final list = watch.list;
  if (watch.error.isNotEmpty && list == null) {
    return PanelWidget(title: title, rows: [(null, _Failed(watch.error))]);
  }
  if (list == null) {
    return const PanelWidget(title: title, rows: [(null, _Loading())]);
  }
  if (list.notes.isEmpty) {
    return const PanelWidget(title: title, rows: [(null, noNotesYet)]);
  }
  return PanelWidget(
    title: title,
    summary: Builder(
      builder: (context) {
        final theme = NushiTheme.of(context);
        return Text('${list.total}', style: theme.ui(theme.t.textMuted));
      },
    ),
    rows: [
      (null, _NoteRows(chat, list.notes.take(notesShown).toList())),
      if (watch.error.isNotEmpty) (null, _Failed(watch.error)),
      if (list.total > notesShown)
        (
          null,
          Align(
            alignment: Alignment.centerLeft,
            child: LinkText(
              'All ${list.total} in Files',
              onTap: () => showInFiles(chat, notesFolder),
            ),
          ),
        ),
    ],
  );
}

/// How far a row's text sits in from its press's edge, as the Artifacts
/// widget's rows: the names line up with the other cards' text, the
/// press reaching into the card's padding.
const _inset = 6.0;

/// The notes' rows.
class _NoteRows extends StatelessWidget {
  const new(this.chat, this.notes);

  final ChatState chat;
  final List<NoteRow> notes;

  @override
  Widget build(BuildContext context) => LayoutBuilder(
    builder: (context, box) => OverflowBox(
      minWidth: box.maxWidth + 2 * _inset,
      maxWidth: box.maxWidth + 2 * _inset,
      fit: OverflowBoxFit.deferToChild,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [for (final n in notes) _NoteRow(chat, n)],
      ),
    ),
  );
}

/// The mark of a note's kind: Markdown's page, HTML's window, else a
/// plain file.
IconData noteIcon(String path) => switch (previewKind(path)) {
  PreviewKind.markdown => Icons.description_outlined,
  PreviewKind.html => Icons.web_outlined,
  _ => Icons.insert_drive_file_outlined,
};

/// What a note's kind is called, in its tooltip.
String noteKind(String path) => switch (previewKind(path)) {
  PreviewKind.markdown => 'Markdown',
  PreviewKind.html => 'HTML page',
  final k? => k.label,
  null => 'File',
};

/// One note: its kind's mark, its name, and on the right when it changed;
/// its path, kind and time in its tooltip.
class _NoteRow extends StatelessWidget {
  const new(this.chat, this.note);

  final ChatState chat;
  final NoteRow note;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final changed = note.changed;
    return Tap(
      onTap: () => chat.openInFiles(note.path),
      // The title and the path are the agent's text: plain, so they can't
      // reorder or hide what's around them.
      tooltip: [
        plainName(note.path),
        noteKind(note.path),
        if (changed != null) 'Changed ${ago(changed)}',
      ].join('\n'),
      padding: const EdgeInsets.symmetric(
        horizontal: _inset,
        vertical: 1 + PanelType.rowGap,
      ),
      // Its name wraps to two lines, then is cut: the whole is in the
      // row's tooltip.
      child: Padding(
        padding: const EdgeInsets.symmetric(vertical: 2),
        child: Row(
          crossAxisAlignment: CrossAxisAlignment.start,
          spacing: 8,
          children: [
            Padding(
              padding: const EdgeInsets.only(top: 1.5),
              child: Icon(noteIcon(note.path), size: 15, color: t.textMuted),
            ),
            Expanded(
              child: Text(
                plainName(note.name),
                maxLines: 2,
                overflow: TextOverflow.ellipsis,
                style: theme.ui(t.text),
              ),
            ),
            if (changed != null)
              Text(ago(changed), style: theme.ui(t.textMuted)),
          ],
        ),
      ),
    );
  }
}

/// Why the notes didn't list, in the failure's ink.
class _Failed extends StatelessWidget {
  const new(this.error);

  final String error;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    return Text(
      "Can't list the notes: $error",
      style: theme.ui(theme.t.crashed),
    );
  }
}

/// Three rows' shapes while the daemon lists the notes: a mark, a name
/// and a time each.
class _Loading extends StatelessWidget {
  const new();

  @override
  Widget build(BuildContext context) => Shimmer(
    child: Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      spacing: 10,
      children: [
        for (final w in const [0.7, 0.55, 0.62])
          Row(
            spacing: 8,
            children: [
              const Skeleton.block(width: 15, height: 15),
              Expanded(child: Skeleton.line(widthFactor: w)),
              const Skeleton.line(width: 40),
            ],
          ),
      ],
    ),
  );
}

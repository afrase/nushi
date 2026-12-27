import 'package:nushi/assistant/todo_detail.dart';
import 'package:nushi/assistant/todo_entry.dart';
import 'package:nushi/assistant/todo_focus.dart';
import 'package:nushi/assistant/todo_row.dart';
import 'package:nushi/assistant/todo_rows.dart';
import 'package:nushi/assistant/todo_words.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/github/comment_box.dart';
import 'package:nushi/theme/theme.dart';
import 'package:nushi/transcript/file_links.dart';

// A To do item's notes in its detail (todo_detail.dart): the body of its
// note file, the user's Markdown, drawn, or in a comment box to edit and
// save (ChangeTodo's body op), with what stops an edit here.

/// The key an item's notes box keeps its draft under: its note, or its
/// text while it has none ([textDraftKey]), and still its text while a
/// draft begun before it had a note is kept there.
String notesDraftKey(TodoEntry e) {
  final text = textDraftKey(e.text);
  if (e.note.isEmpty) return text;
  final note = 'todo-body:${e.note}';
  return commentDraft(note).isEmpty && commentDraft(text).isNotEmpty
      ? text
      : note;
}

/// The key of the notes' draft of an item with no note, by its [text]:
/// not its line, which a due date, who it waits on and a new note change.
String textDraftKey(String text) => 'todo-body:$text';

/// [r]'s title was edited from [was] to [now]: its notes' draft under
/// the old title, its version and its open box go to the new one, unless
/// a draft is kept there.
void retitleNotes(TodoRow r, String was, String now) {
  final from = textDraftKey(was);
  final to = textDraftKey(now);
  if (commentDraft(to).isNotEmpty) return;
  keepCommentDraft(to, commentDraft(from));
  keepNotesVersion(to, keptNotesVersion(from));
  keepCommentDraft(from, '');
  keepNotesVersion(from, '');
  if (r.notes case final n? when n.draft == from) n.draft = to;
}

/// Keeps the notes' original [version] beside [draft] so a reopened box
/// still checks for a conflict. An empty version clears it.
void keepNotesVersion(String draft, String version) =>
    keepCommentDraft('version:$draft', version);

/// The notes' version kept for [draft]'s box ([keepNotesVersion]); ''
/// for an item that had no notes then.
String keptNotesVersion(String draft) => commentDraft('version:$draft');

/// Why [r]'s notes can't be edited now, in a tooltip's words; empty
/// when they can.
String notesWhy(TodoRowHost host, TodoRow r) {
  final e = r.entry;
  if (r.notes != null) return 'Editing below.';
  if (r.gone) return todoGoneWords;
  if (r.mark != null) return openAfterChange;
  if (e.done) return 'Done. Untick it to edit its notes.';
  if (notesOutside(e)) return notesOutsideWords;
  if (e.bodyLong) return 'Too long to edit here. Open it in Files.';
  return focusWhy(host.daemon, e);
}

/// The item's notes: drawn, or in their box while edited, with Edit at
/// the heading's right (disabled, its reason in its tooltip, when they
/// can't be edited here).
class TodoNotesPart extends StatelessWidget {
  const new({required this.row, required this.host, super.key});

  final TodoRow row;
  final TodoRowHost host;

  @override
  Widget build(BuildContext context) {
    final why = notesWhy(host, row);
    return TodoDetailPart(
      'Notes',
      trailing: ControlScale.compact(
        child: Button(
          label: 'Edit',
          icon: Icons.edit_outlined,
          tooltip: why,
          onPressed: why.isEmpty ? () => host.editNotes(row) : null,
        ),
      ),
      child: switch (row.notes) {
        final n? => _NotesBox(row: row, host: host, notes: n),
        null => _shown(context),
      },
    );
  }

  /// The notes as they are, or why they don't show here.
  Widget _shown(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final e = row.entry;
    final muted = theme.ui(t.textMuted, size: 12);
    void open() => host.chat.openInFiles(e.note);
    return switch (e) {
      _ when notesOutside(e) => Wrap(
        spacing: 4,
        children: [
          Text('Notes:', style: muted),
          LinkText(e.note, size: 12, onTap: open),
        ],
      ),
      TodoEntry(done: true, note: '') => Text('No notes.', style: muted),
      TodoEntry(done: true) => LinkText(
        'Notes in Files',
        size: 12,
        onTap: open,
      ),
      TodoEntry(bodyLong: true) => Wrap(
        spacing: 6,
        children: [
          Text('Too long to show here.', style: muted),
          LinkText('Open in Files', size: 12, onTap: open),
        ],
      ),
      TodoEntry(body: '') => Text('No notes yet.', style: muted),
      _ => LinkedMarkdown(
        e.body,
        host.chat,
        host.daemon,
        live: false,
        homeOnly: true,
      ),
    };
  }
}

/// The draft and its actions. After a conflict, flag the overwrite above
/// the draft and show the newer notes below it for comparison.
class _NotesBox extends StatelessWidget {
  const new({required this.row, required this.host, required this.notes});

  final TodoRow row;
  final TodoRowHost host;
  final TodoNotes notes;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final theirs = notes.theirs;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      spacing: 10,
      children: [
        if (theirs != null)
          Semantics(
            liveRegion: true,
            child: Text(
              'Notes changed. Overwriting will replace the saved version.',
              style: theme.ui(t.needs, size: 12, weight: FontWeight.w500),
            ),
          ),
        CommentBox(
          key: ValueKey(notes.draft),
          draft: notes.draft,
          initial: row.entry.body,
          allowEmpty: true,
          autofocus: true,
          label: theirs == null ? 'Save' : 'Overwrite notes',
          kind: theirs == null ? ButtonKind.secondary : ButtonKind.destructive,
          runningLabel: 'Saving…',
          hint: 'What it is and why (Markdown)',
          blocked: row.gone ? todoGoneWords : '',
          failed: "Notes weren't saved",
          onCancel: () => host.closeNotes(row),
          onPost: (md) => host.saveNotes(row, md),
        ),
        if (theirs != null)
          TodoDetailPart(
            'Changed meanwhile',
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              spacing: 6,
              children: [
                if (theirs.isEmpty)
                  Text('No notes.', style: theme.ui(t.textMuted, size: 12))
                else
                  Opacity(
                    opacity: 0.75,
                    child: LinkedMarkdown(
                      theirs,
                      host.chat,
                      host.daemon,
                      live: false,
                      homeOnly: true,
                    ),
                  ),
                Text(
                  'Cancel keeps the saved version.',
                  style: theme.ui(t.textMuted, size: 12),
                ),
              ],
            ),
          ),
      ],
    );
  }
}

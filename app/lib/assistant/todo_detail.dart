import 'dart:async';

import 'package:nushi/assistant/todo_focus.dart';
import 'package:nushi/assistant/todo_notes.dart';
import 'package:nushi/assistant/todo_row.dart';
import 'package:nushi/assistant/todo_rows.dart';
import 'package:nushi/assistant/todo_words.dart';
import 'package:nushi/controls/menu.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/github/comment_box.dart' show commentDraft;
import 'package:nushi/theme/theme.dart';
import 'package:nushi/transcript/file_links.dart';

// A To do item opened in place, under its row: its due date, where it
// came from, the files its title names, a chat's quoted text, its notes
// (the body of its note file, the user's Markdown) with Edit, and Chat
// about this. Paths in the quote and the notes link only to files in the
// assistant's home ([LinkedMarkdown.homeOnly]).

/// Why Chat about this can't act on [r] now; empty when it can.
String chatAboutWhy(TodoRowHost host, TodoRow r) {
  if (r.gone) return todoGoneWords;
  if (r.mark != null) return openAfterChange;
  if (notesOutside(r.entry)) return notesOutsideWords;
  return focusWhy(host.daemon, r.entry);
}

/// A selected row's detail, under it. Its notes' box, while open, is
/// the row's ([TodoRow.notes]), so it outlives the detail folding; one
/// left with a draft (the page left, the app quit) opens again as the
/// detail does, on the notes' version it was written on.
class TodoDetail extends StatefulWidget {
  const new({required this.row, required this.host, super.key});

  final TodoRow row;
  final TodoRowHost host;

  @override
  State<TodoDetail> createState() => _TodoDetailState();
}

class _TodoDetailState extends State<TodoDetail> {
  TodoRow get _row => widget.row;

  @override
  void initState() {
    super.initState();
    final key = notesDraftKey(_row.entry);
    if (_row.notes == null &&
        commentDraft(key).isNotEmpty &&
        notesWhy(widget.host, _row).isEmpty) {
      _row.notes = TodoNotes(draft: key, version: keptNotesVersion(key));
    }
  }

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final e = _row.entry;
    final host = widget.host;
    final chatWhy = chatAboutWhy(host, _row);
    return Container(
      width: double.infinity,
      padding: const EdgeInsets.fromLTRB(14, 12, 14, 12),
      decoration: cardBox(t),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        spacing: 12,
        children: [
          _First(row: _row, host: host),
          if (_row.gone)
            Text(
              'No longer on the list.',
              style: theme.ui(t.needs, size: 12, weight: FontWeight.w600),
            ),
          _TitleFiles(row: _row, host: host),
          if (e.quote.isNotEmpty)
            TodoDetailPart(
              'From the chat',
              child: LinkedMarkdown(
                e.quote,
                host.chat,
                host.daemon,
                live: false,
                homeOnly: true,
              ),
            ),
          TodoNotesPart(row: _row, host: host),
          Button(
            label: 'Chat about this',
            icon: Icons.forum_outlined,
            tooltip: chatWhy,
            onPressed: chatWhy.isEmpty ? () => host.open(_row) : null,
          ),
        ],
      ),
    );
  }
}

/// The detail's first line: its due date (a menu), who it waits on,
/// where it came from, and its project.
class _First extends StatelessWidget {
  const new({required this.row, required this.host});

  final TodoRow row;
  final TodoRowHost host;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final e = row.entry;
    final from = fromWords(e);
    final small = theme.ui(t.textMuted, size: 12);
    final why = row.gone
        ? todoGoneWords
        : row.mark == TodoMark.removed
        ? openAfterChange
        : '';
    return Wrap(
      spacing: 10,
      runSpacing: 6,
      crossAxisAlignment: WrapCrossAlignment.center,
      children: [
        if (e.done)
          Text(doneWords(e.doneOn), style: small)
        else
          Menu(
            entries: host.dueMenu(row),
            filter: false,
            builder: (context, open) => NotePill(
              e.due.isEmpty ? 'Add due date' : 'Due ${shortDate(e.due)}',
              icon: Icons.event_outlined,
              trailing: Icons.arrow_drop_down,
              tone: e.overdue ? NoteTone.needs : NoteTone.quiet,
              tip: why.isEmpty ? 'Change its due date' : why,
              onTap: why.isEmpty ? open : null,
            ),
          ),
        if (e.waiting.isNotEmpty)
          NotePill(
            'Waiting on ${e.waiting}',
            icon: Icons.hourglass_empty,
            tip: 'Waiting on ${e.waiting}',
          ),
        if (from.isNotEmpty)
          Wrap(
            spacing: 4,
            crossAxisAlignment: WrapCrossAlignment.center,
            children: [
              Text(e.fromChat.isEmpty ? '$from.' : from, style: small),
              if (e.fromChat.isNotEmpty)
                if (host.chatGone(e.fromChat))
                  Text('“${e.fromTitle}”, now gone.', style: small)
                else
                  LinkText(
                    e.fromTitle.isEmpty ? 'its chat' : e.fromTitle,
                    size: 12,
                    onTap: () => host.openChat(e.fromChat),
                  ),
            ],
          ),
        if (e.project.isNotEmpty)
          Row(
            mainAxisSize: MainAxisSize.min,
            spacing: 4,
            children: [
              Icon(Icons.folder_outlined, size: 14, color: t.textMuted),
              Text(e.project, style: small),
            ],
          ),
      ],
    );
  }
}

/// A part of a To do item's detail: its small heading, [trailing] at its
/// right,
/// then [child].
class TodoDetailPart extends StatelessWidget {
  const new(this.heading, {required this.child, this.trailing, super.key});

  final String heading;
  final Widget child;
  final Widget? trailing;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      spacing: 6,
      children: [
        Row(
          children: [
            Expanded(
              child: Text(
                heading,
                style: theme.ui(
                  t.textSecondary,
                  size: 12,
                  weight: FontWeight.w600,
                ),
              ),
            ),
            ?trailing,
          ],
        ),
        child,
      ],
    );
  }
}

/// The files the item's title names that are in the assistant's home,
/// each a link to it in Files; nothing when none is.
class _TitleFiles extends StatefulWidget {
  const new({required this.row, required this.host});

  final TodoRow row;
  final TodoRowHost host;

  @override
  State<_TitleFiles> createState() => _TitleFilesState();
}

class _TitleFilesState extends State<_TitleFiles> {
  Map<String, String> _named = const {};

  @override
  void initState() {
    super.initState();
    _look();
  }

  @override
  void didUpdateWidget(_TitleFiles old) {
    super.didUpdateWidget(old);
    if (old.row.entry.text != widget.row.entry.text) _look();
  }

  void _look() {
    final h = widget.host;
    _named = namedHomeFiles(widget.row.entry.text);
    if (_named.isNotEmpty) {
      unawaited(h.chat.fileLinks.look(h.daemon, h.chat.id, _named.values));
    }
  }

  @override
  Widget build(BuildContext context) {
    if (_named.isEmpty) return const SizedBox.shrink();
    final chat = widget.host.chat;
    final links = chat.fileLinks;
    return ListenableBuilder(
      listenable: links,
      builder: (context, _) {
        final there = {
          for (final p in _named.values)
            if (links.there(p) ?? false) p,
        };
        if (there.isEmpty) return const SizedBox.shrink();
        final theme = NushiTheme.of(context);
        return Wrap(
          spacing: 8,
          runSpacing: 4,
          crossAxisAlignment: WrapCrossAlignment.center,
          children: [
            Text('Files:', style: theme.ui(theme.t.textMuted, size: 12)),
            for (final p in there)
              LinkText(p, size: 12, onTap: () => chat.openInFiles(p)),
          ],
        );
      },
    );
  }
}

import 'dart:async';

import 'package:nushi/assistant/todo_entry.dart';
import 'package:nushi/assistant/todo_focus.dart';
import 'package:nushi/assistant/todo_row.dart';
import 'package:nushi/assistant/todo_rows.dart';
import 'package:nushi/assistant/todo_words.dart';
import 'package:nushi/controls/menu.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/theme/theme.dart';
import 'package:nushi/transcript/file_links.dart';

// A To do item opened in place, under its row: its due date, where it
// came from, the files its title names, a chat's quoted text, its notes
// (the body of its note file, the user's Markdown) with Edit, and Chat
// about this. Paths in the quote and the notes link only to files in the
// assistant's home ([LinkedMarkdown.homeOnly]).

/// Why Chat about this can't act on [r] now; empty when it can.
String chatAboutWhy(TodoRowHost host, TodoRow r) {
  if (r.mark != null) return openAfterChange;
  if (notesOutside(r.entry)) return notesOutsideWords;
  return focusWhy(host.daemon, r.entry);
}

/// A selected row's detail, under it.
class TodoDetail extends StatelessWidget {
  const new({required this.row, required this.host, super.key});

  final TodoRow row;
  final TodoRowHost host;

  TodoRow get _row => row;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final e = _row.entry;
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
          _TitleFiles(row: _row, host: host),
          if (e.quote.isNotEmpty)
            _Part(
              'From the chat',
              child: LinkedMarkdown(
                e.quote,
                host.chat,
                host.daemon,
                live: false,
                homeOnly: true,
              ),
            ),
          _Notes(row: _row, host: host),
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
    final can = row.mark != TodoMark.removed;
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
              tip: can ? 'Change its due date' : '',
              onTap: can ? open : null,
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

/// A part of the detail: its small heading, then [child].
class _Part extends StatelessWidget {
  const new(this.heading, {required this.child});

  final String heading;
  final Widget child;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      spacing: 6,
      children: [
        Text(
          heading,
          style: theme.ui(
            theme.t.textSecondary,
            size: 12,
            weight: FontWeight.w600,
          ),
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

/// The item's notes as they are, or why they don't show here.
class _Notes extends StatelessWidget {
  const new({required this.row, required this.host});

  final TodoRow row;
  final TodoRowHost host;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final e = row.entry;
    final muted = theme.ui(t.textMuted, size: 12);
    void open() => host.chat.openInFiles(e.note);
    return _Part(
      'Notes',
      child: switch (e) {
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
      },
    );
  }
}

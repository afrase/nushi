import 'dart:async';
import 'dart:convert';

import 'package:connectrpc/connect.dart';
import 'package:nushi/chats/chat.dart';
import 'package:nushi/controls/skeleton.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/files/files_pane.dart' show showInFiles;
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/markdown/markdown.dart';
import 'package:nushi/preview/preview.dart' show FileWatch;
import 'package:nushi/theme/theme.dart';

/// The memory file the Memory page opens on, its line count beside it.
const memoryFile = 'MEMORY.md';

/// The user's own file about himself.
const soulFile = 'SOUL.md';

/// The journal's row in the list: its pick shows the newest day.
const journalRow = 'journal/';

/// "45 lines", "1 day": [n] and its noun.
String counted(int n, String noun) => '$n $noun${n == 1 ? '' : 's'}';

/// [data]'s lines, a last line break ending the last one.
int lineCount(List<int> data) {
  if (data.isEmpty) return 0;
  final text = utf8.decode(data, allowMalformed: true);
  return '\n'.allMatches(text).length + (text.endsWith('\n') ? 0 : 1);
}

/// A folder of the assistant's home as the Files pane lists it
/// (WatchChatFolder), again each time it changes, while this lives and
/// the window shows. [entries] is null until it is listed; a folder the
/// daemon refuses (gone, or a link out) lists empty.
class FolderWatch extends ChangeNotifier {
  new(this.daemon, this.chatId, this.path) {
    daemon.macView.windowShows.addListener(_windowChanged);
    if (daemon.macView.window) _watch();
  }

  final Daemon daemon;
  final String chatId;

  /// Relative to the chat's folder ("memory").
  final String path;

  List<FolderEntry>? entries;

  /// The names of its regular files, sorted.
  List<String> get files => [
    for (final e in entries ?? const <FolderEntry>[])
      if (e.kind == 'file') e.name,
  ]..sort();

  StreamSubscription<WatchChatFolderResponse>? _sub;
  Timer? _waiting;
  bool _refused = false;
  bool _disposed = false;

  void _watch() {
    _sub = daemon.client
        .watchChatFolder(WatchChatFolderRequest(chatId: chatId, path: path))
        .listen(
          (r) {
            final l = r.folders.where((f) => f.path == path).firstOrNull;
            entries = l == null || l.missing ? const [] : [...l.entries];
            notifyListeners();
          },
          onError: (Object e) {
            _sub = null;
            // Refused (the folder is gone, or leads out): empty, as the
            // tree says it. Anything else (the daemon went away): again.
            if (e is ConnectException && e.code != Code.unavailable) {
              _refused = true;
              entries = const [];
              notifyListeners();
            } else {
              _again();
            }
          },
          onDone: () {
            if (_sub == null) return;
            _sub = null;
            _again();
          },
          cancelOnError: true,
        );
  }

  void _again() {
    _waiting?.cancel();
    _waiting = Timer(const Duration(seconds: 2), () {
      if (!_disposed && daemon.macView.window) _watch();
    });
  }

  void _windowChanged() {
    _waiting?.cancel();
    unawaited(_sub?.cancel());
    _sub = null;
    if (daemon.macView.window && !_refused) _watch();
  }

  @override
  void dispose() {
    _disposed = true;
    daemon.macView.windowShows.removeListener(_windowChanged);
    _waiting?.cancel();
    unawaited(_sub?.cancel());
    super.dispose();
  }
}

/// What the Memory page lists of the assistant's home (spec 10.5):
/// `MEMORY.md`, read for its line count; `memory/`'s topics; `journal/`'s
/// days. Read through the chat's own file reading and folder listing, the
/// Files pane's.
class MemoryFiles extends ChangeNotifier {
  new(Daemon daemon, ChatState chat)
    : memory = FileWatch(daemon, chat.id, memoryFile),
      topics = FolderWatch(daemon, chat.id, 'memory'),
      journal = FolderWatch(daemon, chat.id, 'journal') {
    for (final l in _parts) {
      l.addListener(notifyListeners);
    }
  }

  final FileWatch memory;
  final FolderWatch topics;
  final FolderWatch journal;

  List<ChangeNotifier> get _parts => [memory, topics, journal];

  /// `MEMORY.md`'s lines; null until read, or while it isn't there.
  int? get memoryLines => switch (memory.file) {
    final f? when !f.missing && !f.tooLarge => lineCount(f.data),
    _ => null,
  };

  /// `memory/`'s topics as paths in the home ("memory/people.md"); null
  /// until listed.
  List<String>? get topicPaths => topics.entries == null
      ? null
      : [for (final f in topics.files) 'memory/$f'];

  /// The journal's days; null until listed.
  int? get journalDays => journal.entries == null ? null : journal.files.length;

  /// The newest day of the journal ("journal/2026-10-28.md"), by name;
  /// null for none.
  String? get newestDay => switch (journal.files) {
    [] => null,
    final days => 'journal/${days.last}',
  };

  /// What a pick in the list shows: the file itself, or the journal's
  /// newest day (null while it has none).
  String? shown(String picked) => picked == journalRow ? newestDay : picked;

  /// The list's rows, in order: each its id, its name and what's counted
  /// beside it ('' for nothing). Topics not listed yet are left out.
  List<({String id, String name, String count})> get rows => [
    (
      id: memoryFile,
      name: memoryFile,
      count: memoryLines == null ? '' : counted(memoryLines!, 'line'),
    ),
    for (final p in topicPaths ?? const <String>[]) (id: p, name: p, count: ''),
    (
      id: journalRow,
      name: 'journal',
      count: journalDays == null ? '' : counted(journalDays!, 'day'),
    ),
    (id: soulFile, name: soulFile, count: ''),
  ];

  @override
  void dispose() {
    for (final l in _parts) {
      l
        ..removeListener(notifyListeners)
        ..dispose();
    }
    super.dispose();
  }
}

/// The picked file, read only, as Markdown: its path, its line count and
/// **Open in Files** over it, then the file in a card. [path] is null
/// for a journal with no day yet; [watch] reads [path].
class MemoryFileView extends StatelessWidget {
  const new({
    required this.chat,
    required this.path,
    required this.watch,
    super.key,
  });

  final ChatState chat;
  final String? path;
  final FileWatch? watch;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final path = this.path;
    final watch = this.watch;
    if (path == null || watch == null) {
      return Text('No journal days yet', style: theme.ui(t.textMuted));
    }
    return ListenableBuilder(
      listenable: watch,
      builder: (context, _) {
        final f = watch.file;
        final lines = f == null || f.missing || f.tooLarge
            ? null
            : lineCount(f.data);
        return Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          spacing: 8,
          children: [
            Row(
              crossAxisAlignment: CrossAxisAlignment.baseline,
              textBaseline: TextBaseline.alphabetic,
              children: [
                // Its own row: a Flexible beside a Spacer would take half
                // the room (docs/agents/testing.md's Renders).
                Expanded(
                  child: Row(
                    crossAxisAlignment: CrossAxisAlignment.baseline,
                    textBaseline: TextBaseline.alphabetic,
                    children: [
                      Flexible(
                        child: Text(
                          path,
                          maxLines: 1,
                          overflow: TextOverflow.ellipsis,
                          style: theme.ui(t.text, weight: FontWeight.w600),
                        ),
                      ),
                      if (lines != null) ...[
                        const SizedBox(width: 8),
                        Text(
                          counted(lines, 'line'),
                          style: theme.ui(t.textMuted, size: 12),
                        ),
                      ],
                    ],
                  ),
                ),
                const SizedBox(width: 12),
                LinkText('Open in Files', onTap: () => showInFiles(chat, path)),
              ],
            ),
            Container(
              decoration: cardBox(t),
              padding: const EdgeInsets.all(16),
              child: _body(theme, f, watch.error),
            ),
          ],
        );
      },
    );
  }

  Widget _body(NushiTheme theme, WatchChatFileResponse? f, String error) {
    final muted = theme.ui(theme.t.textMuted);
    if (error.isNotEmpty) return Text(error, style: muted);
    if (f == null) {
      return const Shimmer(
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          spacing: 10,
          children: [
            Skeleton.line(widthFactor: 0.3, size: 15),
            Skeleton.line(widthFactor: 0.8),
            Skeleton.line(widthFactor: 0.65),
          ],
        ),
      );
    }
    if (f.missing) return Text('Not there yet', style: muted);
    if (f.tooLarge) return Text('Too large to show here', style: muted);
    final text = utf8.decode(f.data, allowMalformed: true);
    if (text.trim().isEmpty) return Text('Empty', style: muted);
    return AgentMarkdown(text);
  }
}

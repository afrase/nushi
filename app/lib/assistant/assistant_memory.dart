import 'package:nushi/assistant/dream_card.dart';
import 'package:nushi/assistant/dream_seen.dart';
import 'package:nushi/assistant/memory_file_list.dart';
import 'package:nushi/assistant/memory_files.dart';
import 'package:nushi/chats/chat.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/preview/preview.dart' show FileWatch;
import 'package:nushi/settings/settings.dart' show dreamSeen;
import 'package:nushi/theme/theme.dart';

/// Daemons whose next Memory page opens on the Last consolidation.
final _dreamAsked = Expando<bool>();

/// Opens [daemon]'s Memory page on the Last consolidation: the dream's
/// sheet's See or undo in Memory, which asks for the dream by name.
void showLastDream(Daemon daemon) {
  _dreamAsked[daemon] = true;
  daemon.go(const AssistantPlace(AssistantPage.memory));
}

/// The assistant's Memory page (spec 10.5): a list at its left of its
/// memory files (`MEMORY.md`, `memory/`'s topics, the journal, `SOUL.md`)
/// and, under them, the Last consolidation; beside it the pick alone, from
/// its top: the file read only as Markdown, or the last dream's card with
/// Undo ([DreamCard]). It opens on `MEMORY.md`: the dream is there to be
/// looked into, not put first (ADR 0168's amendment of 2026-12-17).
/// Narrower than [AssistantMemory.listFrom] the list is a menu over the
/// pick. [chat] is the assistant's, whose files it reads as the Files pane
/// does. Its place asks for [Daemon.dreams] as it opens
/// (`assistant_area.dart`); while the Last consolidation shows, the dream
/// runs that want a look are seen, and the Memory tab's dot, on its entry
/// too, goes ([SeesDreams]).
class AssistantMemory extends StatefulWidget {
  const new({required this.daemon, required this.chat, super.key});

  final Daemon daemon;
  final ChatState chat;

  /// The page's width from which its files are a list at its left.
  static const listFrom = 760.0;

  /// The list's width.
  static const listWidth = 260.0;

  /// The card's and the file's widest.
  static const _widest = 800.0;

  @override
  State<AssistantMemory> createState() => _AssistantMemoryState();
}

class _AssistantMemoryState extends State<AssistantMemory> {
  late MemoryFiles _files;

  /// Sees the dream's flags while the Last consolidation shows.
  SeesDreams? _seen;
  String _picked = memoryFile;

  /// What the list follows: the files, and what the dream's dot does.
  late Listenable _listed;

  /// The watch of the file shown when it isn't `MEMORY.md`, which
  /// [_files] reads already.
  FileWatch? _other;

  /// The right side's scroll, back to its top at each pick.
  final _scroll = ScrollController();

  @override
  void initState() {
    super.initState();
    if (_dreamAsked[widget.daemon] ?? false) _picked = lastDreamRow;
    _start();
  }

  @override
  void didUpdateWidget(AssistantMemory old) {
    super.didUpdateWidget(old);
    if (old.chat.id != widget.chat.id || old.daemon != widget.daemon) {
      _stop();
      _start();
    }
  }

  void _start() {
    _dreamAsked[widget.daemon] = null;
    _files = MemoryFiles(widget.daemon, widget.chat)..addListener(_sync);
    _listed = Listenable.merge([
      _files,
      widget.daemon.schedules,
      widget.daemon.schedulesListed,
      widget.daemon.dreams,
      dreamSeen,
    ]);
    _sync();
  }

  void _stop() {
    _seen?.dispose();
    _seen = null;
    _files
      ..removeListener(_sync)
      ..dispose();
    _other?.dispose();
    _other = null;
  }

  @override
  void dispose() {
    _stop();
    _scroll.dispose();
    super.dispose();
  }

  /// Watches the file the pick shows, as the journal's newest day moves,
  /// and sees the dream while it shows. A picked topic gone from
  /// `memory/` (a dream merged it) gives way to `MEMORY.md`.
  void _sync() {
    if (_files.topicPaths case final topics?
        when _picked.startsWith('memory/') && !topics.contains(_picked)) {
      _picked = memoryFile;
    }
    final dream = _picked == lastDreamRow;
    if (!dream) {
      _seen?.dispose();
      _seen = null;
    } else {
      _seen ??= SeesDreams(widget.daemon);
    }
    final path = dream ? null : _files.shown(_picked);
    if (path == _other?.path || (path == memoryFile && _other == null)) {
      return;
    }
    _other?.dispose();
    _other = path == null || path == memoryFile
        ? null
        : FileWatch(widget.daemon, widget.chat.id, path);
    if (mounted) setState(() {});
  }

  /// Shows [id] from its top. The scroll goes back rather than being
  /// keyed by the pick: narrow, the menu scrolls with it and keeps its
  /// focus through a pick.
  void _pick(String id) {
    setState(() => _picked = id);
    if (_scroll.hasClients) _scroll.jumpTo(0);
    _sync();
  }

  @override
  Widget build(BuildContext context) {
    final t = NushiTheme.of(context).t;
    final dream = _picked == lastDreamRow;
    final path = dream ? null : _files.shown(_picked);
    final watch = path == memoryFile ? _files.memory : _other;
    return ColoredBox(
      color: t.base,
      child: LayoutBuilder(
        builder: (context, box) {
          final wide = box.maxWidth >= AssistantMemory.listFrom;
          // A pick shows from the top ([_pick]).
          final page = SingleChildScrollView(
            controller: _scroll,
            padding: const EdgeInsets.fromLTRB(
              NushiTheme.gutter,
              20,
              NushiTheme.gutter,
              NushiTheme.gutter,
            ),
            child: Align(
              alignment: Alignment.topCenter,
              child: ConstrainedBox(
                constraints: const BoxConstraints(
                  maxWidth: AssistantMemory._widest,
                ),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    if (!wide) ...[
                      ListenableBuilder(
                        listenable: _listed,
                        builder: (context, _) => MemoryFileMenu(
                          files: _files,
                          chat: widget.chat,
                          picked: _picked,
                          onPick: _pick,
                          dot: dreamDot(widget.daemon),
                          off: dreamOff(widget.daemon),
                        ),
                      ),
                      const SizedBox(height: 12),
                    ],
                    if (dream)
                      DreamCard(daemon: widget.daemon, chat: widget.chat)
                    else
                      MemoryFileView(
                        key: ValueKey(path),
                        chat: widget.chat,
                        path: path,
                        watch: watch,
                      ),
                  ],
                ),
              ),
            ),
          );
          if (!wide) return page;
          return Row(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              SizedBox(
                width: AssistantMemory.listWidth,
                child: ListenableBuilder(
                  listenable: _listed,
                  builder: (context, _) => MemoryFileList(
                    files: _files,
                    chat: widget.chat,
                    picked: _picked,
                    onPick: _pick,
                    dot: dreamDot(widget.daemon),
                    off: dreamOff(widget.daemon),
                  ),
                ),
              ),
              VerticalDivider(width: 1, thickness: 1, color: t.line),
              Expanded(child: page),
            ],
          );
        },
      ),
    );
  }
}

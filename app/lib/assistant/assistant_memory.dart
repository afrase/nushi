import 'package:nushi/assistant/dream_card.dart';
import 'package:nushi/assistant/dream_seen.dart';
import 'package:nushi/assistant/memory_file_list.dart';
import 'package:nushi/assistant/memory_files.dart';
import 'package:nushi/chats/chat.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/preview/preview.dart' show FileWatch;
import 'package:nushi/theme/theme.dart';

/// The assistant's Memory page (spec 10.5): its memory files at its left
/// (`MEMORY.md`, `memory/`'s topics, the journal, `SOUL.md`), and beside
/// them the last dream's card with Undo ([DreamCard]) over the picked
/// file, read only as Markdown. Narrower than [AssistantMemory.listFrom]
/// the list is a menu over the card. [chat] is the assistant's, whose
/// files it reads as the Files pane does. Its place asks for
/// [Daemon.dreams] as it opens (`assistant_area.dart`); while it shows,
/// the dream runs that want a look are seen, and the Memory tab's dot
/// goes ([SeesDreams]).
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
  late SeesDreams _seen;
  String _picked = memoryFile;

  /// The watch of the file shown when it isn't `MEMORY.md`, which
  /// [_files] reads already.
  FileWatch? _other;

  @override
  void initState() {
    super.initState();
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
    _seen = SeesDreams(widget.daemon);
    _files = MemoryFiles(widget.daemon, widget.chat)..addListener(_sync);
    _sync();
  }

  void _stop() {
    _seen.dispose();
    _files
      ..removeListener(_sync)
      ..dispose();
    _other?.dispose();
    _other = null;
  }

  @override
  void dispose() {
    _stop();
    super.dispose();
  }

  /// Watches the file the pick shows, as the journal's newest day moves.
  void _sync() {
    final path = _files.shown(_picked);
    if (path == _other?.path || (path == memoryFile && _other == null)) {
      return;
    }
    _other?.dispose();
    _other = path == null || path == memoryFile
        ? null
        : FileWatch(widget.daemon, widget.chat.id, path);
    if (mounted) setState(() {});
  }

  void _pick(String id) {
    setState(() => _picked = id);
    _sync();
  }

  @override
  Widget build(BuildContext context) {
    final t = NushiTheme.of(context).t;
    final path = _files.shown(_picked);
    final watch = path == memoryFile ? _files.memory : _other;
    return ColoredBox(
      color: t.base,
      child: LayoutBuilder(
        builder: (context, box) {
          final wide = box.maxWidth >= AssistantMemory.listFrom;
          final page = SingleChildScrollView(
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
                        listenable: _files,
                        builder: (context, _) => MemoryFileMenu(
                          files: _files,
                          chat: widget.chat,
                          picked: _picked,
                          onPick: _pick,
                        ),
                      ),
                      const SizedBox(height: 12),
                    ],
                    DreamCard(daemon: widget.daemon, chat: widget.chat),
                    const SizedBox(height: 24),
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
                  listenable: _files,
                  builder: (context, _) => MemoryFileList(
                    files: _files,
                    chat: widget.chat,
                    picked: _picked,
                    onPick: _pick,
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

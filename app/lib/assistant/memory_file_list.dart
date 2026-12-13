import 'package:nushi/assistant/memory_files.dart';
import 'package:nushi/chats/chat.dart';
import 'package:nushi/controls/menu.dart';
import 'package:nushi/controls/skeleton.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/files/files_pane.dart' show showInFiles;
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/theme/theme.dart';

/// The Memory page's list of files, at its left: "Files" with **Open home
/// in Files**, then a row a file, the picked one selected; skeleton rows
/// for the topics while `memory/` is listed.
class MemoryFileList extends StatelessWidget {
  const new({
    required this.files,
    required this.chat,
    required this.picked,
    required this.onPick,
    super.key,
  });

  final MemoryFiles files;
  final ChatState chat;
  final String picked;
  final ValueChanged<String> onPick;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final rows = files.rows;
    return ListView(
      padding: const EdgeInsets.fromLTRB(10, 16, 10, 16),
      children: [
        Padding(
          padding: const EdgeInsets.fromLTRB(10, 0, 10, 8),
          child: Row(
            children: [
              Expanded(
                child: Text(
                  'Files',
                  style: theme.ui(t.textSecondary, weight: FontWeight.w600),
                ),
              ),
              LinkText(
                'Open home in Files',
                size: 12,
                onTap: () => showInFiles(chat, ''),
              ),
            ],
          ),
        ),
        for (final r in rows.take(1)) _row(r),
        if (files.topicPaths == null) const _TopicsLoading(),
        for (final r in rows.skip(1)) _row(r),
      ],
    );
  }

  Widget _row(({String id, String name, String count}) r) => _FileRow(
    key: ValueKey(r.id),
    name: r.name,
    count: r.count,
    folder: r.id == journalRow,
    picked: r.id == picked,
    onTap: () => onPick(r.id),
  );
}

/// One file in the list: its icon, its name and its count.
class _FileRow extends StatelessWidget {
  const new({
    required this.name,
    required this.count,
    required this.folder,
    required this.picked,
    required this.onTap,
    super.key,
  });

  final String name;
  final String count;
  final bool folder;
  final bool picked;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    return Tap(
      selected: picked,
      onTap: onTap,
      padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 7),
      child: Row(
        children: [
          Icon(
            folder ? Icons.folder_outlined : Icons.insert_drive_file_outlined,
            size: 15,
            color: t.textMuted,
          ),
          const SizedBox(width: 8),
          Expanded(
            child: Text(
              name,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: theme.ui(
                picked ? t.text : t.textSecondary,
                weight: picked ? FontWeight.w500 : FontWeight.w400,
              ),
            ),
          ),
          if (count.isNotEmpty) ...[
            const SizedBox(width: 8),
            Text(count, style: theme.ui(t.textMuted, size: 12)),
          ],
        ],
      ),
    );
  }
}

/// Two topics' shapes while `memory/` is listed.
class _TopicsLoading extends StatelessWidget {
  const new();

  @override
  Widget build(BuildContext context) => Shimmer(
    // The list lies on the page's own fill, not a card's.
    on: NushiTheme.of(context).t.base,
    child: Column(
      children: [
        for (final w in const [0.6, 0.45])
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 9),
            child: Row(
              children: [
                const Skeleton.block(width: 15, height: 15),
                const SizedBox(width: 8),
                Expanded(child: Skeleton.line(widthFactor: w)),
              ],
            ),
          ),
      ],
    ),
  );
}

/// The files list where the page is narrow: a menu of the files over
/// the card, the picked one's name on it, and **Open home in Files**.
class MemoryFileMenu extends StatelessWidget {
  const new({
    required this.files,
    required this.chat,
    required this.picked,
    required this.onPick,
    super.key,
  });

  final MemoryFiles files;
  final ChatState chat;
  final String picked;
  final ValueChanged<String> onPick;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final rows = files.rows;
    final name =
        rows.where((r) => r.id == picked).firstOrNull?.name ?? memoryFile;
    return Row(
      children: [
        MenuField(
          label: Text(name, style: theme.ui(theme.t.text)),
          filter: false,
          entries: [
            for (final r in rows)
              MenuEntry(
                r.name,
                detail: r.count,
                checked: r.id == picked,
                onPick: () => onPick(r.id),
              ),
          ],
        ),
        const Spacer(),
        LinkText('Open home in Files', onTap: () => showInFiles(chat, '')),
      ],
    );
  }
}

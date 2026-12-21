import 'package:nushi/assistant/dream_seen.dart';
import 'package:nushi/assistant/memory_files.dart';
import 'package:nushi/assistant/schedule_words.dart' show ScheduleTone;
import 'package:nushi/chats/chat.dart';
import 'package:nushi/controls/menu.dart';
import 'package:nushi/controls/plain_tabs.dart' show TabDot;
import 'package:nushi/controls/skeleton.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/files/files_pane.dart' show showInFiles;
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/theme/theme.dart';

/// The Last consolidation's entry in the Memory page's list: its pick shows
/// the last dream's card in the file's place.
const lastDreamRow = ':last-dream';

/// What the list calls [lastDreamRow].
const lastDreamName = 'Last consolidation';

/// What the Last consolidation's entry says while the dream doesn't run.
const offWord = 'Off';

/// The Memory page's list, at its left: "Files" with **Open home in
/// Files**, then a row a file; under them "Consolidation", with **Last
/// consolidation**, marked with the Memory tab's dot while its flag is
/// unseen ([dot]), and "Off" in its count's place while the dream doesn't
/// run ([off]). The picked row is selected; skeleton rows for the topics
/// while `memory/` is listed.
class MemoryFileList extends StatelessWidget {
  const new({
    required this.files,
    required this.chat,
    required this.picked,
    required this.onPick,
    required this.dot,
    required this.off,
    super.key,
  });

  final MemoryFiles files;
  final ChatState chat;
  final String picked;
  final ValueChanged<String> onPick;

  /// The dream's flag while unseen ([dreamDot]); null for none.
  final DreamFlag? dot;

  /// Why the dream doesn't run ([dreamOff]); null while it does.
  final ({String why, ScheduleTone tone})? off;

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
        Padding(
          padding: const EdgeInsets.fromLTRB(10, 20, 10, 8),
          child: Text(
            'Consolidation',
            style: theme.ui(t.textSecondary, weight: FontWeight.w600),
          ),
        ),
        _ListRow(
          key: const ValueKey(lastDreamRow),
          name: lastDreamName,
          count: off == null ? '' : offWord,
          countInk: off?.tone.ink(t),
          tooltip: dot?.why ?? off?.why ?? '',
          icon: const DreamIcon(dot: null),
          dot: dot,
          picked: picked == lastDreamRow,
          onTap: () => onPick(lastDreamRow),
        ),
      ],
    );
  }

  Widget _row(({String id, String name, String count}) r) => _ListRow(
    key: ValueKey(r.id),
    name: r.name,
    count: r.count,
    icon: _FileIcon(folder: r.id == journalRow),
    picked: r.id == picked,
    onTap: () => onPick(r.id),
  );
}

/// A file's icon in the list: a folder for the journal.
class _FileIcon extends StatelessWidget {
  const new({required this.folder});

  final bool folder;

  @override
  Widget build(BuildContext context) => Icon(
    folder ? Icons.folder_outlined : Icons.insert_drive_file_outlined,
    size: 15,
    color: NushiTheme.of(context).t.textMuted,
  );
}

/// The Last consolidation's icon; in the narrow menu, where its words can't
/// carry it, the Memory tab's dot over its top right corner while [dot]
/// is unseen.
class DreamIcon extends StatelessWidget {
  const new({required this.dot, super.key});

  final DreamFlag? dot;

  @override
  Widget build(BuildContext context) {
    final t = NushiTheme.of(context).t;
    final dot = this.dot;
    return Stack(
      clipBehavior: Clip.none,
      children: [
        Icon(Icons.bedtime_outlined, size: 15, color: t.textMuted),
        if (dot != null)
          Positioned(top: -2, right: -3, child: TabDot(dot.tone.ink(t))),
      ],
    );
  }
}

/// One row of the list: its icon, its name and its count, muted unless
/// [countInk]; with [dot], the dream's flag over its name's top right
/// corner as the Memory tab has it; [tooltip] says why.
class _ListRow extends StatelessWidget {
  const new({
    required this.name,
    required this.count,
    required this.icon,
    required this.picked,
    required this.onTap,
    this.countInk,
    this.tooltip = '',
    this.dot,
    super.key,
  });

  final String name;
  final String count;
  final Color? countInk;
  final String tooltip;
  final Widget icon;
  final bool picked;
  final VoidCallback onTap;
  final DreamFlag? dot;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final dot = this.dot;
    final label = Text(
      name,
      maxLines: 1,
      overflow: TextOverflow.ellipsis,
      style: theme.ui(
        picked ? t.text : t.textSecondary,
        weight: picked ? FontWeight.w500 : FontWeight.w400,
      ),
    );
    return Tap(
      selected: picked,
      onTap: onTap,
      tooltip: tooltip,
      padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 7),
      child: Row(
        children: [
          icon,
          const SizedBox(width: 8),
          Expanded(
            child: dot == null
                ? label
                : Align(
                    alignment: Alignment.centerLeft,
                    // Room for the dot past the words.
                    child: Padding(
                      padding: const EdgeInsets.only(right: 8),
                      child: Stack(
                        clipBehavior: Clip.none,
                        children: [
                          label,
                          Positioned(
                            top: -1,
                            right: -8,
                            child: TabDot(dot.tone.ink(t)),
                          ),
                        ],
                      ),
                    ),
                  ),
          ),
          if (count.isNotEmpty) ...[
            const SizedBox(width: 8),
            Text(count, style: theme.ui(countInk ?? t.textMuted, size: 12)),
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

/// The list where the page is narrow: a menu of the files and, under
/// "Consolidation", **Last consolidation**, the Memory tab's dot on its
/// icon while the dream's flag is unseen ([dot]) and "Off" beside it while
/// the dream doesn't run ([off]), over what the pick shows, the picked
/// one's name on it; and **Open home in Files**.
class MemoryFileMenu extends StatelessWidget {
  const new({
    required this.files,
    required this.chat,
    required this.picked,
    required this.onPick,
    required this.dot,
    required this.off,
    super.key,
  });

  final MemoryFiles files;
  final ChatState chat;
  final String picked;
  final ValueChanged<String> onPick;

  /// The dream's flag while unseen ([dreamDot]); null for none.
  final DreamFlag? dot;

  /// Why the dream doesn't run ([dreamOff]); null while it does.
  final ({String why, ScheduleTone tone})? off;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final rows = files.rows;
    final name = picked == lastDreamRow
        ? lastDreamName
        : rows.where((r) => r.id == picked).firstOrNull?.name ?? memoryFile;
    final dot = this.dot;
    return Row(
      children: [
        MenuField(
          // No dot here: the field names the picked file, and the pages
          // field above it has the Memory tab's dot already.
          label: Text(name, style: theme.ui(t.text)),
          filter: false,
          entries: [
            for (final r in rows)
              MenuEntry(
                r.name,
                detail: r.count,
                checked: r.id == picked,
                onPick: () => onPick(r.id),
              ),
            const MenuEntry.heading('Consolidation'),
            MenuEntry(
              lastDreamName,
              mark: DreamIcon(dot: dot),
              detail: off == null ? '' : offWord,
              tooltip: dot?.why ?? off?.why ?? '',
              checked: picked == lastDreamRow,
              onPick: () => onPick(lastDreamRow),
            ),
          ],
        ),
        const Spacer(),
        LinkText('Open home in Files', onTap: () => showInFiles(chat, '')),
      ],
    );
  }
}

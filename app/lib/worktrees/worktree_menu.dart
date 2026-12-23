import 'package:nushi/chats/chat.dart';
import 'package:nushi/controls/folder_button.dart';
import 'package:nushi/controls/menu.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/theme/theme.dart';
import 'package:nushi/worktrees/worktree.dart';

/// Moves [chat] into the worktree [w] that's there, asking first when it
/// has messages (its session is forked there, as for any move).
Future<void> openWorktree(
  BuildContext context,
  ChatState chat,
  Daemon daemon,
  GitWorktree w,
) async {
  final name = w.branch.isEmpty ? folderParts(w.path).$1 : w.branch;
  if (!chat.fresh) {
    final own = chat.worktree;
    final stays = own != null && !own.found
        ? ' Its own worktree and branch ${own.branch} stay, with their '
              'work; Delete offers to remove them.'
        : '';
    final move = await confirm(
      context,
      w.main ? 'Move to the repository?' : 'Move to the worktree of $name?',
      'The chat goes on in ${tildePath(w.path)}, on $name, in a new '
          'session; the current one stays as it was. The agent is told '
          'with the next message. Uncommitted changes stay where they '
          'are.$stays',
      'Move',
    );
    if (!move || !context.mounted) return;
  }
  await tryOrShow(context, () => daemon.moveChat(chat, w.path));
}

/// Moves [chat] into a new worktree of its repository, asking first when
/// it has messages. Not remembered: every new chat starts in the folder
/// itself (ADR 0016's third amendment).
Future<void> _newWorktree(
  BuildContext context,
  ChatState chat,
  Daemon daemon,
) async {
  if (!chat.fresh) {
    final name = chat.home.split('/').last;
    final move = await confirm(
      context,
      'Move to a new worktree?',
      'It goes on in a new worktree of $name, on a new branch from the last '
          'commit there. Uncommitted changes stay where they are: the '
          'worktree starts without them.',
      'Move',
    );
    if (!move || !context.mounted) return;
  }
  await tryOrShow(
    context,
    () => daemon.moveChat(chat, chat.home, worktree: true),
  );
}

/// What a worktree at [path] is called: its folder's name, after its
/// parent's when another worktree in [list] has the same one.
String worktreeName(String path, ListBranchesResponse? list) {
  final parts = path.split('/')..removeWhere((p) => p.isEmpty);
  if (parts.isEmpty) return path;
  final same = list?.worktrees.any(
    (w) => !w.main && w.path != path && w.path.split('/').last == parts.last,
  );
  return (same ?? false) && parts.length > 1
      ? '${parts[parts.length - 2]}/${parts.last}'
      : parts.last;
}

/// What a chat can run in, the same rows wherever it runs now: None (the
/// repository itself), "New worktree…", then the repository's worktrees by
/// name, each with its branch, the one it's in checked. Picking one moves
/// the chat there. Mid-turn the rows are unavailable, under why. [list] is
/// what ListBranches last said (null while it's asked), [error] why its
/// last ask failed, said in one row in the worktrees' place.
List<MenuEntry> worktreeEntries(
  BuildContext context,
  ChatState chat,
  Daemon daemon, {
  required ListBranchesResponse? list,
  String? error,
}) {
  final working = chat.busy || chat.waiting || chat.archived;
  final at = chat.worktree?.path;
  // The chat's own folder there, which may be one inside the repository.
  final repo = GitWorktree(
    path: chat.home,
    branch: list?.worktrees.where((w) => w.main).firstOrNull?.branch,
    main: true,
  );
  MenuEntry entry(
    String label,
    String detail,
    GitWorktree w, {
    bool here = false,
  }) => MenuEntry(
    label,
    detail: detail,
    tooltip: tildePath(w.path),
    checked: here,
    onPick: here
        ? () {}
        : working
        ? null
        : () => openWorktree(context, chat, daemon, w),
    guard: ('move', chat.id),
    running: 'Moving the chat…',
  );
  return [
    if (working)
      MenuEntry.note(
        chat.archived
            ? 'Archived'
            : 'Once the agent is done: it’s working in this folder',
      ),
    entry('None', 'the repository itself', repo, here: at == null),
    MenuEntry(
      'New worktree…',
      onPick: working ? null : () => _newWorktree(context, chat, daemon),
      guard: ('move', chat.id),
      running: 'Moving to a new worktree…',
    ),
    if (error case final e?) ...[
      MenuEntry.divider,
      MenuEntry(e),
    ] else if (list == null) ...[
      MenuEntry.divider,
      loadingEntry('Loading…'),
    ] else if (list.worktrees.any((w) => !w.main)) ...[
      MenuEntry.divider,
      for (final w in list.worktrees)
        if (!w.main)
          entry(
            worktreeName(w.path, list),
            [
              if (w.branch.isEmpty) 'detached HEAD' else w.branch,
              if (w.locked) 'locked',
            ].join(', '),
            w,
            here: at != null && w.current,
          ),
    ],
  ];
}

/// The Environment widget's Worktree row: the worktree the chat runs in,
/// or "None", and [worktreeEntries]' menu; [onOpen] asks for the list
/// again.
class WorktreeMenu extends StatelessWidget {
  const new({
    required this.chat,
    required this.daemon,
    required this.list,
    super.key,
    this.error,
    this.onOpen,
  });

  final ChatState chat;
  final Daemon daemon;
  final ListBranchesResponse? list;
  final String? error;
  final VoidCallback? onOpen;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final wt = chat.worktree;
    return IntrinsicWidth(
      // Within the row's height, as the Branch row: the tint overhangs it.
      child: SizedBox(
        height: 16,
        child: OverflowBox(
          maxHeight: 24,
          child: MenuField(
            compact: true,
            onOpen: onOpen,
            tooltip: wt == null ? '' : tildePath(wt.path),
            entries: worktreeEntries(
              context,
              chat,
              daemon,
              list: list,
              error: error,
            ),
            label: wt == null
                ? const Text('None')
                : Row(
                    mainAxisSize: MainAxisSize.min,
                    children: [
                      Icon(
                        worktreeIcon,
                        size: 13,
                        color: theme.t.textSecondary,
                      ),
                      const SizedBox(width: 5),
                      Flexible(
                        child: Text(
                          worktreeName(wt.path, list),
                          style: theme.code(theme.t.text, size: 12),
                          overflow: TextOverflow.ellipsis,
                        ),
                      ),
                    ],
                  ),
          ),
        ),
      ),
    );
  }
}

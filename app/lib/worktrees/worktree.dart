import 'dart:async';

import 'package:nushi/changes/chat_changes.dart';
import 'package:nushi/chats/chat.dart';
import 'package:nushi/controls/folder_button.dart';
import 'package:nushi/controls/menu.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/motion/motion.dart';
import 'package:nushi/theme/theme.dart';
import 'package:nushi/worktrees/branch_dialogs.dart';
import 'package:nushi/worktrees/branch_menu.dart';
import 'package:nushi/worktrees/cleanup_parts.dart';
import 'package:nushi/worktrees/worktree_menu.dart';

/// The icon that marks a worktree.
const IconData worktreeIcon = Icons.account_tree_outlined;

/// The Environment widget's rows for a chat in a git repository, each in
/// its place whatever they say: the worktree it runs in, or None, a menu
/// of all it can run in ([WorktreeMenu]); its branch, in the repository's
/// own folder a menu that switches it ([BranchMenu]), in a worktree its
/// name with Rename branch… (between turns); and in a worktree its base,
/// last, as only a worktree has one. [branch] is the branch checked out in
/// the chat's folder, [list] what ListBranches said of it, asked again
/// by [onOpen], [error] why its last ask failed; [onChanged] once Rename
/// branch… renamed it or a switch switched it, [onChanges] shows the
/// Changes view.
List<(String?, Widget)> worktreeRows(
  BuildContext context,
  ChatState chat,
  Daemon daemon,
  String branch, {
  ListBranchesResponse? list,
  String? error,
  VoidCallback? onOpen,
  VoidCallback? onChanged,
  VoidCallback? onChanges,
}) {
  final wt = chat.worktree;
  final theme = NushiTheme.of(context);
  Widget name(String text) => Text(
    text,
    style: theme.code(theme.t.text, size: 12),
    overflow: TextOverflow.ellipsis,
  );
  return [
    if (wt != null || !chat.archived)
      (
        'Worktree',
        WorktreeMenu(
          chat: chat,
          daemon: daemon,
          list: list,
          error: error,
          onOpen: onOpen,
        ),
      ),
    (
      'Branch',
      wt == null
          ? BranchMenu(
              chat: chat,
              daemon: daemon,
              branch: branch,
              list: list,
              error: error,
              onOpen: onOpen,
              onSwitched: onChanged,
              onChanges: onChanges,
            )
          : Row(
              mainAxisSize: MainAxisSize.min,
              children: [
                Flexible(
                  // The whole name, which a narrow panel cuts.
                  child: tooltip(context, branch, name(branch)),
                ),
                const SizedBox(width: 6),
                // Within the row's height: the icon's tint overhangs it.
                SizedBox(
                  width: 16,
                  height: 16,
                  child: OverflowBox(
                    maxWidth: 24,
                    maxHeight: 24,
                    child: IconTap(
                      Icons.edit_outlined,
                      size: 13,
                      tooltip: 'Rename branch…',
                      onTap: chat.busy
                          ? null
                          : () async {
                              if (await renameBranch(context, chat, daemon)) {
                                onChanged?.call();
                              }
                            },
                    ),
                  ),
                ),
              ],
            ),
    ),
    if (wt != null) ('Base', name(wt.base)),
  ];
}

/// Under the composer of a chat without messages, as in Claude Code: its
/// folder and, in a git repository, its worktree as a chip with the
/// Environment widget's menu ([worktreeEntries]).
class NewChatBar extends StatefulWidget {
  const new({required this.chat, required this.daemon, super.key});

  final ChatState chat;
  final Daemon daemon;

  @override
  State<NewChatBar> createState() => _NewChatBarState();
}

class _NewChatBarState extends State<NewChatBar> {
  ChatState get chat => widget.chat;
  Daemon get daemon => widget.daemon;

  /// The chat's folder as it stands: whether it's in git, and its
  /// worktrees, offered in the chip's menu. Until read, or outside git, no
  /// chip.
  late ChatChanges _changes = ChatChanges.of(daemon, chat)..follow();

  @override
  void didUpdateWidget(NewChatBar old) {
    super.didUpdateWidget(old);
    if (old.chat == widget.chat) return;
    _changes.unfollow();
    _changes = ChatChanges.of(daemon, chat)..follow();
  }

  @override
  void dispose() {
    _changes.unfollow();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) =>
      ListenableBuilder(listenable: _changes, builder: (context, _) => _bar());

  Widget _bar() {
    final git = _changes.span?.status.git ?? false;
    return Row(
      children: [
        Flexible(
          child: FolderButton(chat: chat, daemon: daemon, path: false),
        ),
        // Known a moment after the folder: it comes in, not pops.
        if (git) Flexible(child: Enter.pop(child: _chip(context))),
      ],
    );
  }

  Widget _chip(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final wt = chat.worktree;
    final color = wt != null ? t.accentInk : t.textSecondary;
    return Menu(
      onOpen: () => unawaited(_changes.listBranches()),
      entries: worktreeEntries(
        context,
        chat,
        daemon,
        list: _changes.branches,
        error: _changes.branchesError,
      ),
      builder: (context, open) => DecoratedBox(
        decoration: BoxDecoration(
          color: wt != null ? t.accentSoft : t.raised,
          borderRadius: BorderRadius.circular(NushiTheme.pill),
        ),
        child: Tap(
          onTap: chat.busy || chat.waiting ? null : open,
          tooltip: wt == null ? '' : tildePath(wt.path),
          radius: NushiTheme.pill,
          padding: const EdgeInsets.fromLTRB(9, 3, 6, 3),
          child: Row(
            mainAxisSize: MainAxisSize.min,
            spacing: 4,
            children: [
              Icon(worktreeIcon, size: 12, color: color),
              Flexible(
                child: Text(
                  wt == null
                      ? 'No worktree'
                      : worktreeName(wt.path, _changes.branches),
                  style: theme.ui(color, size: 12),
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                ),
              ),
              Icon(Icons.keyboard_arrow_down, size: 14, color: color),
            ],
          ),
        ),
      ),
    );
  }
}

/// The Delete dialog's choices for a chat's worktree and branch, each on by
/// default only when nothing would be lost; forcing follows from the
/// warning shown. The branch goes only with the worktree (git keeps a
/// branch a worktree has checked out), and the worktree stays while another
/// chat works in it (the daemon refuses: WorktreePlan.others, API 92).
class WorktreeChoices extends StatelessWidget {
  const new({
    required this.plan,
    required this.remove,
    required this.branch,
    required this.onChanged,
    super.key,
  });

  final WorktreePlan plan;
  final bool remove;
  final bool branch;
  final void Function({required bool remove, required bool branch}) onChanged;

  /// The choices that start on for [plan]: (remove, branch).
  static (bool, bool) defaults(WorktreePlan plan) {
    final st = plan.state;
    final remove = plan.others.isEmpty && st.error.isEmpty && !st.losesWork;
    return (remove, remove && st.commits == 0 && !st.branchGone);
  }

  /// These choices for the request.
  static WorktreeChoice choice(
    WorktreePlan plan, {
    required bool remove,
    required bool branch,
  }) => WorktreeChoice(
    path: plan.worktree.path,
    removeWorktree: remove,
    forceWorktree: remove && plan.state.needsForce,
    detached: remove ? plan.state.detached : 0,
    deleteBranch: remove && branch,
    forceBranch: remove && branch && plan.state.commits > 0,
  );

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final wt = plan.worktree;
    final st = plan.state;
    final base = wt.base;
    Widget note(String text, {bool warn = false}) => Padding(
      padding: const EdgeInsets.only(left: 32, bottom: 2),
      child: Text(
        text,
        style: theme.ui(warn ? t.crashed : t.textMuted, size: 12),
      ),
    );
    Widget choice(
      String label,
      String what, {
      required bool value,
      required ValueChanged<bool>? onChanged,
    }) => Row(
      children: [
        Checkbox(
          value: value,
          visualDensity: VisualDensity.compact,
          onChanged: onChanged == null ? null : (v) => onChanged(v!),
        ),
        Text(label, style: theme.ui(onChanged == null ? t.textMuted : t.text)),
        const SizedBox(width: 8),
        Flexible(
          child: Text(
            what,
            overflow: TextOverflow.ellipsis,
            style: theme.code(t.textMuted, size: 11.5),
          ),
        ),
      ],
    );
    if (st.error.isNotEmpty) {
      return Text(
        'Its worktree ${tildePath(wt.path)} and branch ${wt.branch} stay: '
        'Nushi can’t tell what’s in them (${st.error}).',
        style: theme.ui(t.textSecondary),
      );
    }
    final changes = st.changed == 1 ? '1 file' : '${st.changed} files';
    final commits = st.commits == 1 ? '1 commit' : '${st.commits} commits';
    final others = plan.others;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        choice(
          'Remove the worktree',
          '.worktrees/${wt.path.split('/').last}',
          value: remove && others.isEmpty,
          onChanged: others.isNotEmpty
              ? null
              : (v) => onChanged(remove: v, branch: branch),
        ),
        if (others.isNotEmpty)
          note(
            '“${others.join('”, “')}” '
            '${others.length == 1 ? 'works' : 'work'} in it too, so it stays.',
          )
        else if (st.gone)
          note('Its folder was already removed outside Nushi.')
        else ...[
          if (st.changed > 0)
            note(
              '$changes with uncommitted or untracked changes would be lost.',
              warn: true,
            ),
          if (st.ignored > 0)
            note(
              '${st.ignoredFiles} (.env, build output…) would be lost.',
              warn: true,
            ),
        ],
        if (others.isEmpty && st.detached > 0)
          note('${st.detachedCommits} would be lost.', warn: true),
        if (st.branchGone)
          note('Its branch ${wt.branch} was already deleted.')
        else ...[
          choice(
            'Delete the branch',
            wt.branch,
            value: remove && branch,
            onChanged: remove
                ? (v) => onChanged(remove: remove, branch: v)
                : null,
          ),
          if (!remove)
            note(
              'Only with the worktree: git won’t delete a checked-out branch.',
            )
          else if (st.commits > 0)
            note('$commits that $base doesn’t have would be lost.', warn: true)
          else
            note('$base has all of its commits.'),
        ],
      ],
    );
  }
}

import 'package:nushi/changes/changes_span.dart';
import 'package:nushi/chats/chat.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/theme/theme.dart';
import 'package:nushi/worktrees/related_worktrees.dart';

// Where a chat's commits are, when its own agent made them in a worktree
// of its own and the chat's folder has none (ADR 0081's amendment of
// 2026-12-11): the Changes view says so where its diff would be, and the
// Changes widget in a row of its own.

/// The worktrees [chat]'s own agent made (`own`, API 169: an older daemon
/// sends none) that are there, hold commits of their own and aren't
/// merged, but the chat's own folder: the newest first. A subagent's or a
/// run's are the Worktrees widget's to show.
List<RelatedWorktree> commitsElsewhere(ChatState chat) => [
  for (final w in chat.relatedElsewhere)
    if (w.own &&
        w.state == 'present' &&
        w.lastHead.isNotEmpty &&
        w.lastHead != w.baseCommit &&
        !w.merged &&
        !w.pullMerged)
      w,
];

/// The worktrees [chat]'s commits are in, by [commitsElsewhere], while
/// [span], the chat's own folder's, has no commits past the chat's own base
/// ([ChangeSpan.branchAhead], so the scope tab never changes it); none for
/// a related worktree's span. [empty]: the scope shown has no changes.
List<RelatedWorktree> commitsShownElsewhere(
  ChatState chat,
  ChangeSpan? span, {
  required bool empty,
}) {
  if (!empty ||
      span == null ||
      span.readOnly ||
      !span.status.git ||
      span.branchAhead != 0) {
    return const [];
  }
  return commitsElsewhere(chat);
}

/// Where [worktrees] are, in a sentence: the newest by name, then how many
/// more. [whole]: the name's hyphens don't break, so a narrow line never
/// splits it into what reads as two words.
String commitsElsewhereLine(
  List<RelatedWorktree> worktrees, {
  bool whole = false,
}) {
  final named = worktreeName(worktrees.first);
  final name = whole ? named.replaceAll('-', '\u2011') : named;
  final more = worktrees.length - 1;
  return more == 0
      ? "This chat's commits are in $name, another worktree."
      : "This chat's commits are in $name and "
            '${more == 1 ? '1 other worktree' : '$more other worktrees'}.';
}

/// The Changes view's word where its diff would be while the chat's commits
/// are in [worktrees]: that its folder has none, where they are, and Show
/// its changes, which shows the newest of them as a click on its row
/// would (ADR 0081: only a click reads one). [actions] follow it.
class CommitsElsewhereNote extends StatelessWidget {
  const new(this.chat, this.worktrees, {super.key, this.actions = const []});

  final ChatState chat;
  final List<RelatedWorktree> worktrees;
  final List<Widget> actions;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final newest = worktrees.first;
    return Padding(
      padding: const EdgeInsets.symmetric(horizontal: 24),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        spacing: 6,
        children: [
          Text(
            "No changes in the chat's folder",
            textAlign: TextAlign.center,
            style: theme.ui(t.text),
          ),
          Text(
            commitsElsewhereLine(worktrees, whole: true),
            textAlign: TextAlign.center,
            style: theme.ui(t.textSecondary),
          ),
          const SizedBox(height: 6),
          Wrap(
            alignment: WrapAlignment.center,
            spacing: 8,
            runSpacing: 8,
            children: [
              Button(
                label: 'Show its changes',
                tooltip: 'Shows ${worktreeName(newest)} here, read only',
                onPressed: () => chat.related.pick(chat.related.keyOf(newest)),
              ),
              ...actions,
            ],
          ),
        ],
      ),
    );
  }
}

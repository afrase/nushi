import 'package:nushi/chats/chat.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/worktrees/branch_menu.dart';

/// Whether [chat] offers Move chat here in Changes: not an archived chat
/// nor a side chat, whose folder is its chat's (ADR 0150).
bool offersMoveHere(ChatState chat, Daemon daemon) =>
    !chat.archived && daemon.sideOf(chat.id) == null;

/// Changes' Move chat here for the related worktree [worktree] (ADR 0150's
/// amendment of 2026-12-11): the Environment widget's move into a worktree
/// that's there, its question included, so the chat runs there and its
/// Changes, Push and pull request follow. In the bar's Push slot while the
/// worktree shows read only, and beside Show its changes. While the agent
/// works or waits on the user, or once the worktree is removed, it stays,
/// off, saying why, so it never comes late or moves. [short]: no icon;
/// [bare]: its icon alone, the words in its tooltip.
class MoveChatHere extends StatelessWidget {
  const new(
    this.chat,
    this.daemon,
    this.worktree, {
    super.key,
    this.icon = true,
    this.short = false,
    this.bare = false,
  });

  final ChatState chat;
  final Daemon daemon;
  final RelatedWorktree worktree;
  final bool icon;
  final bool short;
  final bool bare;

  static const label = 'Move chat here';

  @override
  Widget build(BuildContext context) => ListenableBuilder(
    listenable: chat,
    builder: (context, _) {
      final w = worktree;
      final gone = w.state != 'present';
      final working = chat.busy || chat.waiting;
      final why = gone
          ? 'The worktree was removed'
          : working
          ? 'Once the agent is done'
          : "Makes this worktree the chat's folder: the agent goes on here "
                'in a new session';
      return Button(
        label: bare ? '' : label,
        icon: icon && (bare || !short) ? Icons.drive_file_move_outline : null,
        tooltip: bare ? '$label\n\n$why' : why,
        guard: ('move', chat.id),
        onPressed: gone || working
            ? null
            : () => openWorktree(
                context,
                chat,
                daemon,
                GitWorktree(path: w.path, branch: w.branch),
              ),
      );
    },
  );
}

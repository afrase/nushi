import 'dart:math';

import 'package:nushi/changes/chat_changes.dart';
import 'package:nushi/chats/chat.dart';
import 'package:nushi/controls/folder_button.dart';
import 'package:nushi/controls/menu.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/text/plain_text.dart';
import 'package:nushi/text/text_width.dart';
import 'package:nushi/theme/theme.dart';
import 'package:nushi/worktrees/related_worktrees.dart';

/// The least of a gone worktree's name the menu's label keeps beside how
/// it went.
const double _nameLeast = 60;

/// The switcher's name for what the chat itself runs in.
const _ownFolder = "Chat's folder";

/// [chat]'s related worktrees the menu lists: those there, newest first,
/// but the chat's own folder; a removed one isn't listed, but for the one
/// shown, which stays until another is picked (ADR 0081's amendment of
/// 2026-12-11).
List<RelatedWorktree> relatedRows(ChatState chat) {
  final related = chat.related;
  return [
    for (final w in chat.relatedElsewhere)
      if (w.state == 'present' ||
          (related.shown != null && related.keyOf(w) == related.shown))
        w,
  ];
}

/// The Changes bar's pick of what the view shows: [chat]'s folder or a
/// related worktree, at most [width] wide. A menu, not tabs (ADR 0071):
/// there can be many, and long-named. In sections, never filtered, so its
/// headings always show. [changes], the chat's folder as last read, names
/// its branch.
class WorktreeMenu extends StatelessWidget {
  const new(this.chat, {required this.width, this.changes, super.key});

  final ChatState chat;
  final double width;
  final ChatChanges? changes;

  @override
  Widget build(BuildContext context) {
    final related = chat.related;
    final picked = related.picked;
    final rows = relatedRows(chat);
    final branch = plainName(changes?.span?.status.branch ?? '');
    return ConstrainedBox(
      constraints: BoxConstraints(maxWidth: width),
      child: MenuField(
        compact: true,
        filter: false,
        tooltip: picked == null
            ? 'Show another worktree'
            : "Nushi doesn't stage or commit here; comments go to the "
                  "chat's agent",
        label: switch (picked) {
          null => const Text(_ownFolder),
          // Gone, it's muted as its widget row is, and says how it went
          // after its name, as the pull request's picker sets its parts.
          // The word is never cut: the name is, and in a narrow bar's
          // menu the word is the short one, so some of the name shows.
          final w when w.state != 'present' => LayoutBuilder(
            builder: (context, box) {
              final theme = NushiTheme.of(context);
              final muted = theme.ui(theme.t.textMuted, size: 12);
              double widthOf(String s) =>
                  textWidth(context, s, muted, merge: false);

              var end = worktreeEnd(w);
              if (box.maxWidth - widthOf(end) < _nameLeast) end = 'Removed';
              return Row(
                mainAxisSize: MainAxisSize.min,
                spacing: 6,
                children: [
                  ConstrainedBox(
                    constraints: BoxConstraints(
                      maxWidth: max(0, box.maxWidth - widthOf(end) - 6),
                    ),
                    child: Text(
                      worktreeName(w),
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: muted,
                    ),
                  ),
                  Flexible(
                    child: Text(
                      end,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: muted,
                    ),
                  ),
                ],
              );
            },
          ),
          final w => Text(worktreeName(w)),
        },
        entries: [
          MenuEntry(
            _ownFolder,
            detail: branch,
            tooltip: tildePath(chat.folder),
            checked: picked == null,
            onPick: () => related.pick(null),
          ),
          if (rows.isNotEmpty) const MenuEntry.heading('Related worktrees'),
          for (final w in rows)
            if (related.keyOf(w) case final key?) // each is: of the list
              MenuEntry(
                worktreeName(w),
                detail: relatedDetail(w),
                muted: w.state != 'present',
                tooltip: tildePath(w.path),
                checked: key == related.shown,
                onPick: () => related.pick(key),
              ),
        ],
      ),
    );
  }
}

/// A related worktree's row's detail: how it ended ([worktreeEnd]), with
/// its last commit for a detached one gone, else "detached" for a
/// detached one.
String relatedDetail(RelatedWorktree w) {
  final end = worktreeEnd(w);
  final detached = w.branch.isEmpty;
  if (w.state != 'present' && detached && w.lastHead.isNotEmpty) {
    return '$end, ${w.lastHead.substring(0, min(7, w.lastHead.length))}';
  }
  if (end.isNotEmpty) return end;
  return detached ? 'detached' : '';
}

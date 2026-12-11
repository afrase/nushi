import 'dart:math';

import 'package:nushi/changes/chat_changes.dart';
import 'package:nushi/changes/move_chat_here.dart';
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

/// The repository's other worktrees the menu lists, from [changes]'
/// listing (ListBranches, read with the chat's folder): all but the one
/// the chat runs in and those a related row shows ([relatedRows]); the
/// main folder first, then by name. A related record removed doesn't
/// keep out a worktree made at its path again.
List<GitWorktree> otherRows(ChatState chat, ChatChanges? changes) {
  final listed = changes?.branches?.worktrees ?? const <GitWorktree>[];
  final related = {for (final w in relatedRows(chat)) w.path};
  return [
    for (final w in listed)
      if (!w.current &&
          w.path != chat.folder &&
          w.path != chat.worktree?.path &&
          !related.contains(w.path))
        w,
  ]..sort(
    (a, b) => a.main != b.main
        ? (a.main ? -1 : 1)
        : otherName(a).compareTo(otherName(b)),
  );
}

/// The repository's worktree [w]'s name: its branch, else its folder's.
String otherName(GitWorktree w) {
  final branch = plainName(w.branch);
  return branch.isNotEmpty ? branch : plainName(w.path.split('/').last);
}

/// The Changes bar's pick of what the view shows: [chat]'s folder, a
/// related worktree or another of the repository's, at most [width] wide.
/// A menu, not tabs (ADR 0071): there can be many, and long-named. In
/// sections, never filtered, so its headings always show. [changes], the
/// chat's folder as last read, names its branch and lists the others.
class WorktreeMenu extends StatelessWidget {
  const new(this.chat, {required this.width, this.changes, super.key});

  final ChatState chat;
  final double width;
  final ChatChanges? changes;

  @override
  Widget build(BuildContext context) {
    final related = chat.related;
    final picked = related.picked;
    final other = related.other;
    final rows = relatedRows(chat);
    final others = otherRows(chat, changes);
    final branch = plainName(changes?.span?.status.branch ?? '');
    final daemon = changes?.daemon;
    final moveHere = daemon != null && offersMoveHere(chat, daemon);
    return ConstrainedBox(
      constraints: BoxConstraints(maxWidth: width),
      child: MenuField(
        compact: true,
        filter: false,
        tooltip: other != null
            ? [
                "Nushi doesn't stage, commit or take comments here",
                // Only where the bar offers it: not in an archived or a
                // side chat.
                if (moveHere) "Move chat here makes it the chat's folder",
              ].join(': ')
            : picked == null
            ? 'Show another worktree'
            : "Nushi doesn't stage or commit here; comments go to the "
                  "chat's agent",
        label: switch (picked) {
          // Kept while shown, though the listing no longer has it.
          null when other != null => Text(otherName(other)),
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
            checked: picked == null && other == null,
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
          if (others.isNotEmpty) const MenuEntry.heading('Other worktrees'),
          for (final w in others)
            MenuEntry(
              otherName(w),
              detail: [
                if (w.main) 'Main folder',
                if (w.branch.isEmpty) 'detached',
                if (w.locked) 'locked',
              ].join(', '),
              tooltip: tildePath(w.path),
              checked: w.path == other?.path,
              onPick: () => related.pickOther(w),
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

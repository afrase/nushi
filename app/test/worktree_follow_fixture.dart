// A chat whose agent committed in a worktree it made itself, beside the
// chat's own (ADR 0081's and 0150's amendments of 2026-12-11), for the
// tests and renders of Changes saying where the commits are and of Move
// chat here. Invented: the repository atlas, the chat's worktree
// brisk-otter, the agent's feed-pagination.

import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';

import 'fake_daemon.dart';
import 'harness.dart';

const followRepo = '/Users/me/code/atlas';
const followChatFolder = '$followRepo/.worktrees/brisk-otter';
const followAgentFolder = '$followRepo/.worktrees/feed-pagination';
final String followBase = 'b' * 40;

/// A related worktree of the chat's: its own agent's, present, with
/// commits, unless said.
RelatedWorktree followWorktree(
  String name, {
  String? branch,
  String dir = '.worktrees',
  String state = 'present',
  bool own = true,
  bool merged = false,
  String runId = '',
  String? head,
  String call = 'own1',
}) => RelatedWorktree(
  path: '$followRepo/$dir/$name',
  branch: branch ?? name,
  baseCommit: followBase,
  lastHead: head ?? 'c' * 40,
  callId: call,
  state: state,
  own: own,
  merged: merged,
  runId: runId,
);

/// The agent's feed-pagination.
final RelatedWorktree followFeed = followWorktree('feed-pagination');

final GetDiffResponse _diff = GetDiffResponse(
  files: [
    FileChange(
      path: 'internal/feed/page.go',
      oldText: 'package feed\n\nfunc Page() []Post { return all() }\n',
      newText:
          'package feed\n\n// Page returns one page of posts after cursor.\n'
          'func Page(cursor string, n int) ([]Post, string) {\n'
          '\treturn pageAfter(cursor, n)\n}\n',
      added: 4,
      removed: 1,
      status: 'modified',
    ),
    FileChange(
      path: 'internal/feed/page_test.go',
      newText: 'package feed\n',
      added: 1,
      status: 'added',
    ),
    FileChange(
      path: 'web/feed.ts',
      oldText: 'load()\n',
      newText: 'loadMore(cursor)\n',
      added: 1,
      removed: 1,
      status: 'modified',
    ),
  ],
);

/// The folder's status: the chat's own with [chatAhead] commits and
/// [chatFiles] changed, the agent's 3 ahead.
GetFolderStatusResponse _status(
  String folder, {
  required String chatFolder,
  required int chatAhead,
  required int chatFiles,
}) => folder == chatFolder && chatFolder == followChatFolder
    ? GetFolderStatusResponse(
        git: true,
        branch: 'nushi/paginate-feed',
        defaultBase: 'origin/main',
        unpublished: true,
        ahead: chatAhead,
        files: chatFiles,
        added: chatFiles,
      )
    : GetFolderStatusResponse(
        git: true,
        branch: folder.split('/').last,
        defaultBase: 'origin/main',
        ahead: 3,
        files: 3,
        added: 6,
        removed: 2,
        unpublished: true,
      );

/// The app on chat c ('Paginate the feed', Claude), in the chat's worktree
/// or, [moved], in the agent's, with [related] its related worktrees and
/// [worktrees] the repository's, as git lists them.
Future<(FakeDaemon, Daemon)> openFollow(
  WidgetTester tester, {
  required List<RelatedWorktree> related,
  Size size = const Size(1700, 900),
  Brightness? brightness,
  bool moved = false,
  ChatStatus? status,
  int chatAhead = 0,
  int chatFiles = 0,
  List<GitWorktree> worktrees = const [],
}) async {
  final folder = moved ? followAgentFolder : followChatFolder;
  final c = chat('c', 'claude', 'Paginate the feed', folder: folder)
    ..status = status ?? ChatStatus()
    ..worktree = moved
        ? Worktree(
            repo: followRepo,
            path: followAgentFolder,
            branch: 'feed-pagination',
            base: 'origin/main',
            found: true,
          )
        : Worktree(
            repo: followRepo,
            path: followChatFolder,
            branch: 'nushi/paginate-feed',
            base: 'origin/main',
          );
  final fake = FakeDaemon([c])
    ..chatItems['c'] = [
      userSays('u', 'Make a worktree for the feed pagination and do it.'),
      agentSays('a', 'Done: three commits on feed-pagination.'),
    ]
    ..answer = (input) => switch (input) {
      GetRelatedWorktreesRequest() => GetRelatedWorktreesResponse(
        worktrees: related,
      ),
      GetRelatedWorktreeStatsRequest(:final paths) =>
        GetRelatedWorktreeStatsResponse(
          stats: [
            for (final p in paths)
              RelatedWorktreeStats(
                path: p,
                files: 3,
                added: 6,
                removed: 2,
                ahead: 3,
              ),
          ],
        ),
      GetFolderStatusRequest(folder: final f) => _status(
        f,
        chatFolder: folder,
        chatAhead: chatAhead,
        chatFiles: chatFiles,
      ),
      ListBranchesRequest() => ListBranchesResponse(
        worktrees: [
          for (final w in worktrees) w.deepCopy()..current = w.path == folder,
        ],
      ),
      ListCommitsRequest(folder: final f) => ListCommitsResponse(
        commits: f == followChatFolder && chatAhead == 0
            ? const []
            : [Commit(hash: '7' * 40, short: '7777777', subject: 'Page it')],
      ),
      GetDiffRequest(folder: final f) =>
        f == followChatFolder && chatFiles == 0 ? GetDiffResponse() : _diff,
      _ => null,
    };
  final d = await openApp(tester, fake, size: size, brightness: brightness);
  return (fake, d);
}

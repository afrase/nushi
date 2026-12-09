import 'dart:async';

import 'package:nushi/controls/freshness.dart';
import 'package:nushi/controls/loading.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/github/comment_box.dart';
import 'package:nushi/github/github_card.dart';
import 'package:nushi/github/github_comment.dart';
import 'package:nushi/github/github_parts.dart';
import 'package:nushi/github/github_review.dart';
import 'package:nushi/github/item_chats.dart';
import 'package:nushi/github/pulls/pull_polls.dart';
import 'package:nushi/github/pulls/pull_reactions.dart';
import 'package:nushi/keys/keys.dart';
import 'package:nushi/text/clock.dart';
import 'package:nushi/theme/theme.dart';
import 'package:nushi/transcript/copy_selection_area.dart';

/// An issue's details: how fresh they are (as a pull request's page says
/// it, ADR 0046), its state, title, author (marked when outside the
/// repository), labels and assignees, Start work and its chats, its text
/// and its reactions (shown only), its comments with theirs, and a box for
/// a comment.
class GitHubIssuePane extends StatefulWidget {
  const new({
    required this.daemon,
    required this.ref,
    super.key,
    this.refreshes,
  });

  final Daemon daemon;
  final GitHubRef ref;

  /// The GitHub view's bar's Refresh and ⌘R, which the page takes while it
  /// shows.
  final PageRefresh? refreshes;

  @override
  State<GitHubIssuePane> createState() => _GitHubIssuePaneState();
}

class _GitHubIssuePaneState extends State<GitHubIssuePane> {
  GitHubIssue? _issue;
  String? _error; // why the last ask failed: shown, or its line's tooltip
  ViewPoll? _poll;

  /// How fresh the issue is: GitHub's last answer, whether an ask is under
  /// way or failed, a Refresh's hold.
  late final _fresh = Freshness(_changed)..asking = true;

  void _changed() {
    if (mounted) setState(() {});
  }

  @override
  void initState() {
    super.initState();
    unawaited(_load());
    _poll = viewPoll(
      () => const Duration(minutes: 1),
      () => unawaited(_load(quiet: true)),
    );
    widget.refreshes?.lent = _refreshed;
    minuteClock.addListener(_changed); // "Updated 2m ago" moves on
  }

  @override
  void dispose() {
    _poll?.cancel();
    widget.refreshes?.takeBack(_refreshed);
    minuteClock.removeListener(_changed);
    _fresh.endHold();
    super.dispose();
  }

  /// The bar's Refresh (or ⌘R): asked now, the line busy for
  /// Waits.refreshShown at least, as a pull request's page's is.
  Future<void> _refreshed() => _fresh.refreshAsked(_load);

  /// The newest [_load]'s number: an older answer (a poll overtaken by the
  /// reload after a post) is dropped.
  int _asked = 0;

  Future<void> _load({bool quiet = false, bool said = true}) async {
    final n = ++_asked;
    // Its line says so (", refreshing"); true already as it opens. Not
    // [said]: the control that asked says it.
    if (said && !_fresh.asking) setState(() => _fresh.asking = true);
    try {
      final r = await widget.daemon.client.getGitHubIssue(
        GetGitHubIssueRequest(ref: widget.ref, quiet: quiet),
      );
      if (mounted && n == _asked) {
        setState(() {
          _issue = r.issue;
          _fresh.ok();
          _error = null;
        });
      }
    } on Object catch (e) {
      // What shows stays, its line saying it couldn't refresh and why on
      // hover; with nothing shown, the error in its place.
      if (mounted && n == _asked) {
        setState(() {
          _fresh.lastFailed = true;
          _error = errorText(e);
        });
      }
    } finally {
      if (mounted && n == _asked && _fresh.asking) {
        setState(() => _fresh.asking = false);
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final i = _issue;
    if (i == null) {
      return Center(child: LoadingText('Loading…', error: _error));
    }
    final it = i.item;
    return CopySelectionArea(
      child: ListView(
        padding: const EdgeInsets.fromLTRB(20, 8, 20, 20),
        children: [
          // How fresh it is, always, as a pull request's page says it
          // (docs/design.md's state cues).
          if (_fresh.lineText(
                context,
                always: true,
                why: _error,
                size: 11.5,
                key: const ValueKey('issue-fresh'),
              )
              case final line?)
            Padding(
              padding: const EdgeInsets.only(bottom: 4),
              child: Align(alignment: Alignment.centerRight, child: line),
            ),
          Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Expanded(
                child: Text.rich(
                  TextSpan(
                    children: [
                      TextSpan(text: it.title),
                      TextSpan(
                        text: '  ${it.ref.repo}#${it.ref.number}',
                        style: theme.code(t.textMuted, size: 12),
                      ),
                    ],
                  ),
                  // design: off the type scale, to move to a step
                  style: theme.ui(t.text, size: 16, weight: FontWeight.w600),
                ),
              ),
              IconTap(
                Icons.open_in_new,
                tooltip: 'Open on GitHub',
                onTap: it.url.isEmpty ? null : () => openWeb(context, it.url),
              ),
            ],
          ),
          const SizedBox(height: 4),
          Wrap(
            spacing: 10,
            runSpacing: 4,
            children: [
              // As the card and the chip say it (Not planned, gray).
              Text(
                stateWord(it),
                style: theme.ui(
                  itemInk(t, it, pull: false),
                  size: 12,
                  weight: FontWeight.w500,
                ),
              ),
              if (i.labels.isNotEmpty)
                Text(
                  i.labels.join(', '),
                  style: theme.ui(t.textSecondary, size: 12),
                ),
              if (i.assignees.isNotEmpty)
                Text(
                  'Assigned to ${i.assignees.join(', ')}',
                  style: theme.ui(t.textSecondary, size: 12),
                ),
            ],
          ),
          const SizedBox(height: 8),
          ItemChats(
            widget.daemon,
            it.ref,
            leading: StartWork(daemon: widget.daemon, item: it),
          ),
          CommentEntry(
            GitHubComment(
              author: it.author,
              outside: i.outside,
              body: i.body,
              // When it was opened; a daemon that doesn't say has only
              // when it last changed, and the line says so.
              createdMs: it.createdMs > 0 ? it.createdMs : it.updatedMs,
            ),
            updated: it.createdMs == 0,
          ),
          if (i.body.isEmpty)
            Text('No description', style: theme.ui(t.textMuted, size: 12)),
          // The description's reactions, shown only: reacting to the issue
          // itself is left to GitHub's page (#88). None from a daemon that
          // doesn't read them, as when there are none.
          if (i.reactions.isNotEmpty)
            Padding(
              padding: const EdgeInsets.only(top: 6),
              child: Reactions(it.id, i.reactions),
            ),
          // Reacting as on a pull request's: GitHub's addReaction takes
          // an issue's comment's node id as well.
          for (final c in i.conversation)
            CommentEntry(
              c,
              reacting: (
                daemon: widget.daemon,
                host: it.ref.host,
                onChanged: _load,
              ),
            ),
          const SizedBox(height: 16),
          CommentBox(
            draft: githubDraft(it.ref, 'comment'),
            hint: 'Comment on the issue (Markdown; $cmdEnterLabel posts it)',
            onPost: (text) async {
              await widget.daemon.client.addGitHubComment(
                AddGitHubCommentRequest(
                  host: it.ref.host,
                  subject: it.id,
                  body: text,
                ),
              );
              // Posting… holds until it shows: the line stays still.
              await _load(said: false);
            },
          ),
        ],
      ),
    );
  }
}

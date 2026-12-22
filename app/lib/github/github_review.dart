import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/github/comment_box.dart';
import 'package:nushi/run_state.dart';
import 'package:nushi/spelling/spell_check.dart';
import 'package:nushi/spelling/spell_field.dart';
import 'package:nushi/text/plain_text.dart';
import 'package:nushi/theme/theme.dart';

/// An inline comment of my review not sent yet, and the head commit its
/// lines are of: a push moves the lines, so it's sent only while the pull
/// request is still at that head.
typedef ReviewDraft = ({GitHubDraft comment, String head});

/// The lines [d] is on, as they're said: `line 5`, `lines 3–5`.
String draftLines(GitHubDraft d) =>
    d.startLine > 0 ? 'lines ${d.startLine}–${d.line}' : 'line ${d.line}';

/// My review's inline comments not sent yet, by pull request; on the Mac
/// they outlive a restart (ADR 0073). They go to GitHub with the review
/// (Review…), never before.
final Map<String, List<ReviewDraft>> _drafts = runMap();

/// Says the drafts changed, for the views that show them.
final ValueNotifier<int> draftsChanged = ValueNotifier(0);

String _key(GitHubRef r) => '${r.host} ${r.repo} ${r.number}';

/// The key of the box on [r] for [what] (`comment`, `review`,
/// `thread <id>`, `line <path>…`), whose text is kept until posted
/// ([CommentBox.draft]).
String githubDraft(GitHubRef r, String what) => 'github ${_key(r)} $what';

/// Every pull request's drafts, by key.
Map<String, List<ReviewDraft>> get keptReviewDrafts => _drafts;

/// Puts back the drafts read at start.
void restoreReviewDrafts(Map<String, List<ReviewDraft>> drafts) => _drafts
  ..clear()
  ..addAll(drafts);

/// A pull request's drafts.
List<ReviewDraft> reviewDrafts(GitHubRef r) => _drafts[_key(r)] ?? const [];

/// Keeps a pull request's drafts.
void setDrafts(GitHubRef r, List<ReviewDraft> drafts) {
  _drafts[_key(r)] = drafts;
  draftsChanged.value++;
}

/// No pull request's drafts (tests: each starts with none).
@visibleForTesting
void forgetReviewDrafts() {
  _drafts.clear();
  draftsChanged.value = 0;
}

/// Asks for the review (comment, approve, request changes, and what it
/// says) and submits it with the drafts, and with my review pending on
/// GitHub if there is one; then [onDone]. The drafts of an older head
/// aren't sent: they're listed, to copy or remove. On [mine], my own pull
/// request, it only comments: GitHub refuses the rest.
Future<void> submitReview(
  BuildContext context,
  Daemon daemon,
  GitHubPull pull, {
  required Future<void> Function() onDone,
  bool mine = false,
}) async {
  final chat = SpellChat.of(context); // the dialog's route is outside it
  final sent = await showDialog<bool>(
    context: context,
    builder: (_) =>
        SpellChat(chat, child: _ReviewDialog(daemon, pull, mine: mine)),
  );
  if (sent ?? false) await onDone();
}

class _ReviewDialog extends StatefulWidget {
  const new(this.daemon, this.pull, {required this.mine});

  final Daemon daemon;
  final GitHubPull pull;
  final bool mine;

  @override
  State<_ReviewDialog> createState() => _ReviewDialogState();
}

class _ReviewDialogState extends State<_ReviewDialog> {
  var _event = 'comment';
  bool _busy = false;
  String? _error;

  /// What the review says, kept (Cancel too) until it's submitted; spell
  /// checked ([SpellField]).
  late final String _draft = githubDraft(widget.pull.item.ref, 'review');
  late final ComposerText _body = ComposerText()
    ..text = commentDraft(_draft)
    ..addListener(() => keepCommentDraft(_draft, _body.text));

  @override
  void dispose() {
    _body.dispose();
    super.dispose();
  }

  Future<void> _submit() async {
    final p = widget.pull;
    setState(() {
      _busy = true;
      _error = null;
    });
    final drafts = [
      for (final d in reviewDrafts(p.item.ref))
        if (d.head == p.headOid) d.comment,
    ];
    try {
      await widget.daemon.client.submitGitHubReview(
        SubmitGitHubReviewRequest(
          host: p.item.ref.host,
          pull: p.item.id,
          headOid: p.headOid,
          pendingReview: p.pendingReview,
          event: _event,
          body: _body.text.trim(),
          drafts: drafts,
        ),
      );
      // Cleared here, not from the dialog's result: once GitHub has them
      // they must never go with another review.
      setDrafts(p.item.ref, [
        for (final d in reviewDrafts(p.item.ref))
          if (!drafts.any((s) => identical(s, d.comment))) d,
      ]);
      keepCommentDraft(_draft, '');
      if (mounted) Navigator.pop(context, true);
    } on Object catch (e) {
      if (mounted) setState(() => _error = errorText(e));
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final p = widget.pull;
    final drafts = reviewDrafts(p.item.ref);
    final older = drafts.where((d) => d.head != p.headOid).toList();
    final n = drafts.length - older.length;
    final inline = [
      if (n > 0) '${counted(n, 'inline comment')} from here',
      if (p.pendingComments > 0)
        '${p.pendingComments} in your review pending on GitHub',
    ];
    // Once it's sent it can't be called off (Esc, the barrier): it stays to
    // say how it went.
    final dialog = nushiDialog(
      'Review #${p.item.ref.number}',
      SizedBox(
        width: 440,
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            if (!widget.mine) ...[
              Segmented(
                value: _event,
                onCard: true,
                segments: const [
                  ('comment', 'Comment'),
                  ('approve', 'Approve'),
                  ('request_changes', 'Request changes'),
                ],
                onChanged: (v) => setState(() => _event = v),
              ),
              const SizedBox(height: 10),
            ],
            SpellField(
              _body,
              builder: (context, focus, menu) => TextField(
                controller: _body,
                focusNode: focus,
                autofocus: true,
                minLines: 3,
                maxLines: 8,
                enabled: !_busy,
                onTap: menu.tapped,
                contextMenuBuilder: menu.toolbar,
                decoration: const InputDecoration(
                  hintText: 'What the review says (Markdown)',
                  isDense: true,
                ),
              ),
            ),
            const SizedBox(height: 8),
            Text(
              inline.isEmpty
                  ? 'No inline comments: select lines in Files to add some'
                  : 'With ${inline.join(' and ')}.',
              style: theme.ui(t.textMuted, size: 12),
            ),
            if (older.isNotEmpty) ..._older(theme, older),
            if (_error case final e?)
              Padding(
                padding: const EdgeInsets.only(top: 8),
                child: Text(e, style: theme.ui(t.crashed, size: 12)),
              ),
          ],
        ),
      ),
      [
        Button(
          label: 'Cancel',
          onPressed: _busy ? null : () => Navigator.pop(context, false),
        ),
        Button(
          label: 'Submit review',
          runningLabel: 'Submitting…',
          running: _busy,
          kind: ButtonKind.primary,
          onPressed: _busy ? null : _submit,
        ),
      ],
    );
    return PopScope(canPop: !_busy, child: dialog);
  }

  /// The drafts of an [older] head, which stay here: a push may have moved
  /// their lines, or taken their file out of the diff, where nothing else
  /// would show them.
  List<Widget> _older(NushiTheme theme, List<ReviewDraft> older) {
    final t = theme.t;
    return [
      const SizedBox(height: 12),
      Text(
        '${counted(older.length, 'inline comment')} from an older commit '
        "won't be sent: the lines may have moved. Copy the text to new "
        'lines in Files, or remove it.',
        style: theme.ui(t.needs, size: 12),
      ),
      const SizedBox(height: 6),
      // Less of it in a short window: the rest scrolls.
      Flexible(
        child: ConstrainedBox(
          constraints: const BoxConstraints(maxHeight: 220),
          child: SingleChildScrollView(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [for (final d in older) _olderRow(theme, d)],
            ),
          ),
        ),
      ),
    ];
  }

  Widget _olderRow(NushiTheme theme, ReviewDraft d) {
    final t = theme.t;
    final ref = widget.pull.item.ref;
    return Row(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Expanded(
          child: Padding(
            padding: const EdgeInsets.symmetric(vertical: 4),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                Text(
                  '${d.comment.path}, ${draftLines(d.comment)}',
                  style: theme.ui(t.textMuted, size: 11.5),
                ),
                SelectableText(d.comment.body, style: theme.ui(t.text)),
              ],
            ),
          ),
        ),
        IconTap(
          Icons.close,
          size: 13,
          tooltip: 'Remove',
          onTap: () => setState(
            () => setDrafts(ref, [
              for (final x in reviewDrafts(ref))
                if (!identical(x.comment, d.comment)) x,
            ]),
          ),
        ),
      ],
    );
  }
}

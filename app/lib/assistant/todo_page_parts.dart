import 'package:nushi/controls/skeleton.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/motion/disclosure.dart';
import 'package:nushi/theme/theme.dart';

// The To do page's smaller parts: its headings, its loading, failed and
// held states.

/// What the page says with nothing on the list.
const todoEmpty =
    'Nothing on your list. Add to it above, or ask the assistant.';

/// What the page says while the assistant's home moves.
const todoHeld =
    "The assistant's home is moving. Your list shows once that's done.";

/// What the page says when its first listing failed for [why].
String failedWords(String why) =>
    "Couldn't read your list: ${why.endsWith('.') ? why : '$why.'}";

/// A section's name over its rows.
class TodoHeading extends StatelessWidget {
  const new(this.words, {super.key});

  final String words;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    return Padding(
      padding: const EdgeInsets.fromLTRB(2, 20, 0, 4),
      child: Text(
        words,
        style: theme.ui(
          theme.t.textSecondary,
          size: 12,
          weight: FontWeight.w600,
        ),
      ),
    );
  }
}

/// A folded section's heading: a chevron and its name, no count; a click
/// folds or unfolds it, the heading staying put.
class TodoFoldHeading extends StatelessWidget {
  const new(this.words, {required this.open, required this.onTap, super.key});

  final String words;
  final bool open;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    return Padding(
      padding: const EdgeInsets.only(top: 4),
      child: Align(
        alignment: Alignment.centerLeft,
        child: Tap(
          onTap: onTap,
          tooltip: open ? 'Fold $words' : 'Show $words',
          padding: const EdgeInsets.fromLTRB(2, 7, 8, 7),
          child: Row(
            mainAxisSize: MainAxisSize.min,
            spacing: 4,
            children: [
              TurnChevron(open: open, size: 14, color: t.textSecondary),
              Text(
                words,
                style: theme.ui(
                  t.textSecondary,
                  size: 12,
                  weight: FontWeight.w600,
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}

/// The list empty, in place of its sections.
class TodoEmptyLine extends StatelessWidget {
  const new({super.key});

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    return Padding(
      padding: const EdgeInsets.fromLTRB(2, 22, 0, 6),
      child: Text(todoEmpty, style: theme.ui(theme.t.textMuted)),
    );
  }
}

/// The page while it can't show the list: its first listing failed (its
/// reason and Try again), or the home is moving.
class TodoPageNote extends StatelessWidget {
  const new failed(String this.why, {required this.onRetry, super.key});

  const new held({super.key}) : why = null, onRetry = null;

  final String? why;
  final Future<void> Function()? onRetry;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final why = this.why;
    return Padding(
      padding: const EdgeInsets.fromLTRB(
        NushiTheme.gutter,
        24,
        NushiTheme.gutter,
        NushiTheme.gutter,
      ),
      child: Align(
        alignment: Alignment.topCenter,
        child: ConstrainedBox(
          constraints: const BoxConstraints(maxWidth: 840),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            spacing: 10,
            children: [
              Text(
                why == null ? todoHeld : failedWords(why),
                style: theme.ui(why == null ? t.textSecondary : t.crashed),
              ),
              if (onRetry case final retry?)
                Align(
                  alignment: Alignment.centerLeft,
                  child: Button(label: 'Try again', onPressed: retry),
                ),
            ],
          ),
        ),
      ),
    );
  }
}

/// The list on its way: eight rows as skeletons in one shimmer.
class TodoSkeleton extends StatelessWidget {
  const new({super.key});

  @override
  Widget build(BuildContext context) {
    Widget row(double width) => Padding(
      padding: const EdgeInsets.fromLTRB(10, 7, 6, 7),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          const Skeleton.block(width: 18, height: 18),
          const SizedBox(width: 12),
          Expanded(child: Skeleton.line(widthFactor: width)),
        ],
      ),
    );
    return SingleChildScrollView(
      padding: const EdgeInsets.fromLTRB(
        NushiTheme.gutter,
        20,
        NushiTheme.gutter,
        NushiTheme.gutter,
      ),
      child: Align(
        alignment: Alignment.topCenter,
        child: ConstrainedBox(
          constraints: const BoxConstraints(maxWidth: 840),
          child: Shimmer(
            on: NushiTheme.of(context).t.base,
            child: Column(
              key: const ValueKey('todo-skeleton'),
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                const Skeleton.block(width: double.infinity, height: 34),
                const SizedBox(height: 16),
                for (final w in [0.55, 0.45, 0.5, 0.4, 0.6, 0.35, 0.5, 0.45])
                  row(w),
              ],
            ),
          ),
        ),
      ),
    );
  }
}

import 'package:nushi/assistant/todo_entry.dart';
import 'package:nushi/assistant/todo_watch.dart';
import 'package:nushi/assistant/todo_words.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/theme/theme.dart';

/// The day's stale question, under Today: one card on the raised fill, a
/// question mark, the daemon's words (“Sort the old recipe binders” has
/// waited four weeks. Still want it?), then Keep, Someday, Remove and Not
/// now. The pressed one spins, its label kept; any answer ends the
/// question for the day, and the card goes with the list that comes.
class TodoQuestionCard extends StatefulWidget {
  const new({required this.watch, required this.ask, super.key});

  final TodoWatch watch;
  final TodoAsk ask;

  /// The card's width from which its answers sit beside its words.
  static const answersBesideFrom = 720.0;

  @override
  State<TodoQuestionCard> createState() => _TodoQuestionCardState();
}

class _TodoQuestionCardState extends State<TodoQuestionCard> {
  final _runner = Runner();

  @override
  void dispose() {
    _runner.dispose();
    super.dispose();
  }

  Future<void> _answer(String op) => _runner.run(context, () async {
    final c = await widget.watch.answer(widget.ask, op);
    if (!mounted) return;
    if (c.changed) {
      showToast(Toasts.maybeOf(context), todoChangedWords, replace: true);
    } else if (c.refused.isNotEmpty) {
      showToast(Toasts.maybeOf(context), c.refused, replace: true);
    }
  });

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final ask = widget.ask;
    final quoted = '“${ask.text}”';
    final words = ask.words.startsWith(quoted)
        ? TextSpan(
            children: [
              TextSpan(
                text: quoted,
                style: theme.ui(t.text, weight: FontWeight.w600),
              ),
              TextSpan(text: ask.words.substring(quoted.length)),
            ],
          )
        : TextSpan(text: ask.words);
    // One answer at a time: the runner ignores a second press.
    Widget button(String label, String op, {String tip = ''}) => Button(
      label: label,
      runningLabel: label,
      tooltip: tip,
      kind: op == 'not_now' ? ButtonKind.quiet : ButtonKind.secondary,
      onPressed: () => _answer(op),
    );
    final answers = ControlScale.compact(
      child: Wrap(
        spacing: 6,
        runSpacing: 6,
        children: [
          button('Keep', 'keep', tip: 'Keep it on the list'),
          button('Someday', 'someday', tip: 'Move it to Someday'),
          button('Remove', 'remove', tip: 'Take it off the list'),
          button('Not now', 'not_now', tip: 'Ask again another day'),
        ],
      ),
    );
    final lead = Row(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Padding(
          padding: const EdgeInsets.only(top: 1),
          child: Icon(Icons.help_outline, size: 16, color: t.accentInk),
        ),
        const SizedBox(width: 10),
        Flexible(child: Text.rich(words, style: theme.ui(t.text))),
      ],
    );
    return RepaintBoundary(
      key: const ValueKey('todo-question'),
      child: Container(
        padding: const EdgeInsets.fromLTRB(14, 10, 12, 10),
        decoration: cardBox(t),
        child: LayoutBuilder(
          builder: (context, box) =>
              box.maxWidth >= TodoQuestionCard.answersBesideFrom
              ? Row(
                  children: [
                    Expanded(child: lead),
                    const SizedBox(width: 12),
                    answers,
                  ],
                )
              : Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  spacing: 10,
                  children: [
                    lead,
                    Padding(
                      padding: const EdgeInsets.only(left: 26),
                      child: answers,
                    ),
                  ],
                ),
        ),
      ),
    );
  }
}

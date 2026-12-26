import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/theme/theme.dart';
import 'package:nushi/transcript/questions/question_form.dart';

/// The tabs of a form of several questions: one each, with a check once
/// it's answered, and Submit, the review, after them. On the phone each is
/// a finger's target both ways, its title whole.
class QuestionTabs extends StatelessWidget {
  const new(this.form, {required this.tab, required this.onGo, super.key});

  final QuestionForm form;

  /// The one shown; the questions' count is Submit.
  final int tab;
  final ValueChanged<int> onGo;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final phone = TouchTargets.of(context);
    Widget words(int i, String title, {required bool answered}) => Row(
      mainAxisSize: MainAxisSize.min,
      mainAxisAlignment: MainAxisAlignment.center,
      spacing: 4,
      children: [
        if (answered) Icon(Icons.check, size: 13, color: t.done),
        Flexible(
          child: Text(
            title,
            maxLines: phone ? null : 1,
            overflow: phone ? null : TextOverflow.ellipsis,
            style: theme.ui(i == tab ? t.text : t.textSecondary, size: 12),
          ),
        ),
      ],
    );
    return Wrap(
      spacing: 4,
      runSpacing: 4,
      children: [
        for (final (i, q) in [...form.questions, null].indexed)
          // A finger's target would take the whole row.
          IntrinsicWidth(
            child: Tap(
              onTap: () => onGo(i),
              selected: i == tab,
              padding: EdgeInsets.symmetric(
                horizontal: phone ? 10 : 8,
                vertical: 2,
              ),
              child: ConstrainedBox(
                constraints: BoxConstraints(
                  minWidth: phone ? TouchTargets.size - 20 : 0,
                ),
                child: words(
                  i,
                  q == null ? 'Submit' : q.field.title,
                  answered: q != null && form.said(q).isNotEmpty,
                ),
              ),
            ),
          ),
      ],
    );
  }
}

import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/text/clock.dart';
import 'package:nushi/theme/theme.dart';

/// Whether [e] is a user message Nushi sent as its tag alone, which shows
/// as a label in the column, not as the user's band or bubble: a
/// schedule's (ADR 0168, a [ScheduledLabel]) or a focus chat's Do it
/// (`TodoDoItLabel`).
bool isScheduled(Object? e) =>
    e is Item &&
    e.kind == ItemKind.ITEM_KIND_USER_MESSAGE &&
    (e.scheduled.isNotEmpty || e.todo.isNotEmpty);

/// What a scheduled turn's label says: the schedule's name and when it
/// was sent, "Morning prep, 08:47"; the name alone when the time isn't
/// known.
String scheduledWords(Item item) {
  final at = msTime(item.sent.toInt());
  if (at == null) return item.scheduled;
  return '${item.scheduled}, ${two(at.hour)}:${two(at.minute)}';
}

/// A scheduled turn's user message (ADR 0168): a small clock and which
/// schedule sent it when, in the column's flow on the Mac and the phone
/// alike. The schedule's own text is its file's, which the user wrote or
/// asked for, so the label stands for it rather than repeating it.
class ScheduledLabel extends StatelessWidget {
  const new(this.item, {super.key});

  final Item item;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final ink = theme.t.textMuted;
    return Row(
      spacing: 6,
      children: [
        Icon(Icons.schedule, size: 14, color: ink),
        Expanded(
          child: Text(
            scheduledWords(item),
            maxLines: 1,
            overflow: TextOverflow.ellipsis,
            style: theme.ui(ink, size: 12),
          ),
        ),
      ],
    );
  }
}

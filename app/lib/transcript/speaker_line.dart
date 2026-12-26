import 'package:markdown_view/markdown_view.dart' show Unmarked;
import 'package:nushi/agents/agent_mark.dart';
import 'package:nushi/agents/agents.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/sidebar/assistant_row.dart' show assistantIcon;
import 'package:nushi/text/clock.dart';
import 'package:nushi/theme/theme.dart';
import 'package:nushi/transcript/day_line.dart';
import 'package:nushi/transcript/transcript_entries.dart';

/// Whether [e] is the agent's own: what it said, thought, did or asked. A
/// notice is Nushi's.
bool _agents(Object e) =>
    e is! Item || e.kind != ItemKind.ITEM_KIND_NOTICE && !isUserMessage(e);

/// The entries the agent's name goes above ([SpeakerLine]), each with when
/// it began (0 when no one saw): the first of its own after a message, or
/// after it starts work on its own; not after a label, which already heads
/// its turn ([isColumnLabel]). [whole] when [entries] starts where the chat
/// does: the first of an agent's that spoke first has one too, but a page
/// that starts midway through a turn doesn't.
Map<Object, int> speakerLines(List<Object> entries, {required bool whole}) {
  final out = Map<Object, int>.identity();
  var next = whole;
  for (final e in entries) {
    if (isUserMessage(e)) {
      next = !isColumnLabel(e);
    } else if (e is Item && e.status == 'own_turn') {
      next = true;
    } else if (next && _agents(e)) {
      out[e] = entryAt(e);
      next = false;
    }
  }
  return out;
}

/// When a turn began, by the clock: "14:02", after the day when it isn't
/// today's ("28 Oct, 14:02") unless a [DayLine] says it ([dayShown]).
String turnTime(DateTime at, {bool dayShown = false}) {
  final time = '${two(at.hour)}:${two(at.minute)}';
  final now = clock();
  if (dayShown ||
      (at.year, at.month, at.day) == (now.year, now.month, now.day)) {
    return time;
  }
  final day = '${at.day} ${months[at.month - 1].substring(0, 3)}';
  return at.year == now.year ? '$day, $time' : '$day ${at.year}, $time';
}

/// Who answers, once above a turn of the agent's on the phone: its mark and
/// name, then when it began, if anyone saw. The Mac has its time and
/// actions under the pointer, and the agent in the chat's header. No part
/// of the transcript's text: neither selected nor looked in.
class SpeakerLine extends StatelessWidget {
  const new({
    required this.agent,
    required this.assistant,
    required this.began,
    super.key,
  });

  /// The one for a turn begun [at] (Unix milliseconds, 0 when unknown):
  /// [was], the turn's last, while it says the same, so a word streamed
  /// in builds none of the names over it again. A day that turns changes
  /// the time's words, so it's another then.
  factory of(
    SpeakerLine? was, {
    required String agent,
    required bool assistant,
    required int at,
  }) {
    final began = switch (msTime(at)) {
      final at? => turnTime(at, dayShown: assistant),
      null => '',
    };
    return was != null &&
            (was.agent, was.assistant, was.began) == (agent, assistant, began)
        ? was
        : SpeakerLine(agent: agent, assistant: assistant, began: began);
  }

  /// As Agent.name, such as "claude".
  final String agent;

  /// It's the assistant's chat, which goes by that name whichever agent
  /// runs it, and whose days have lines of their own.
  final bool assistant;

  /// When, in words ([turnTime]); empty when unknown, and then not said.
  final String began;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    return Unmarked(
      child: SelectionContainer.disabled(
        child: Padding(
          padding: const EdgeInsets.only(bottom: 6),
          // As the agents are found, by its own name.
          child: ValueListenableBuilder(
            valueListenable: agentList,
            builder: (context, _, _) => Row(
              spacing: 6,
              children: [
                if (assistant)
                  Icon(assistantIcon, size: 14, color: t.textSecondary)
                else
                  AgentMark(agent),
                Flexible(
                  child: Text(
                    assistant ? 'Assistant' : agentTitle(agent),
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: theme.ui(t.textSecondary, weight: FontWeight.w600),
                  ),
                ),
                if (began.isNotEmpty)
                  Text(began, style: theme.ui(t.textMuted, size: 12)),
              ],
            ),
          ),
        ),
      ),
    );
  }
}

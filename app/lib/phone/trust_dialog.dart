import 'package:nushi/agents/agents.dart';
import 'package:nushi/agents/trust_card.dart';
import 'package:nushi/controls/settled.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/phone/thumb_scroll.dart';
import 'package:nushi/phone/ui.dart';
import 'package:nushi/theme/theme.dart';

/// The phone's trust question: what a folder brings for the agent to run,
/// and the ways on ("Start anyway", or with and without for an agent that
/// can start without, [TrustAsk.canLeaveOut]). It pops with the one taken,
/// null for none.
///
/// It comes where Start chat was, under the finger that pressed it, so the
/// ways on wait before they take one ([Settled]). Cancel is a no at once.
class TrustDialog extends StatelessWidget {
  const new(this.ask, {super.key});

  final TrustAsk ask;

  /// Below this height, or width, for text at its own size, the buttons are
  /// at the end of what scrolls: held in sight they would leave what the
  /// folder runs a line, or none.
  static const _least = Size(240, 300);

  @override
  Widget build(BuildContext context) {
    Widget button(
      String label, {
      ({bool without})? go,
      ButtonKind kind = ButtonKind.secondary,
    }) => Button(
      label: label,
      kind: kind,
      whole: true,
      onPressed: () => Navigator.pop(context, go),
    );
    final actions = [
      button('Cancel'),
      if (ask.canLeaveOut)
        Settled(
          came: true,
          child: button(ask.goOnWithout, go: (without: true)),
        ),
      Settled(
        came: true,
        child: button(ask.goOn, go: (without: false), kind: ButtonKind.primary),
      ),
    ];
    final mq = MediaQuery.of(context);
    final room =
        (mq.padding + mq.viewInsets).deflateSize(mq.size) /
        mq.textScaler.scale(1);
    final small = room.width < _least.width || room.height < _least.height;
    final runs = TrustRuns(ask);
    final title = 'Start ${agentTitle(ask.agent)} here?';
    if (!small) {
      return nushiDialog(
        title,
        // A yes is to all of it.
        ThumbScroll(child: runs),
        actions,
      );
    }
    return nushiDialog(
      title,
      Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        spacing: 8,
        children: [
          runs,
          const SizedBox(height: 8),
          for (final a in actions)
            ControlScale(size: ControlSize.touch, child: a),
        ],
      ),
      const [],
      tight: true,
    );
  }
}

/// What a folder's code runs: each thing, its file (from the folder), and
/// its command, a line of its own, as the Mac's trust card shows it.
class TrustRuns extends StatelessWidget {
  const new(this.ask, {super.key});

  final TrustAsk ask;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      spacing: 8,
      children: [
        Text(
          ask.holdsBack
              ? heldBackWords(ask)
              : 'This folder brings code for it to run:',
          style: phoneText(context, size: 15),
        ),
        for (final FolderRun r in ask.runs)
          Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            spacing: 2,
            children: [
              Text(
                '${r.what} (${trustFileShown(ask, r.file)})',
                style: phoneText(context, size: 15),
              ),
              if (r.command.isNotEmpty)
                Padding(
                  padding: const EdgeInsets.only(left: 12),
                  child: Text(
                    r.command,
                    style: theme.code(t.textSecondary, size: 12),
                  ),
                ),
            ],
          ),
      ],
    );
  }
}

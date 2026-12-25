import 'package:nushi/controls/menu.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';

/// What the transcript offers on a tool call of an agent whose chats go back
/// to a step (`Agent.rewinds_in_place`), in its row's context menu: each is
/// null while it can't be done.
typedef StepActions = ({
  VoidCallback? Function(Item call) rewind,
  VoidCallback? Function(Item call) fork,
});

/// [child], the row of [call] or the card of the question it asks, with
/// what [actions] offers on its step in a context menu.
class StepMenu extends StatelessWidget {
  const new(this.call, this.actions, {required this.child, super.key});

  final Item call;
  final StepActions? actions;
  final Widget child;

  @override
  Widget build(BuildContext context) {
    final rewind = actions?.rewind(call);
    final fork = actions?.fork(call);
    if (rewind == null && fork == null) return child;
    return Menu(
      entries: [
        if (rewind != null)
          MenuEntry(
            'Rewind to here',
            icon: Icons.history,
            tooltip: rewindStepTip,
            onPick: rewind,
            running: 'Rewinding…',
          ),
        if (fork != null)
          MenuEntry('Fork from here', icon: Icons.call_split, onPick: fork),
      ],
      builder: (context, open) => GestureDetector(
        onSecondaryTapUp: (d) => open(d.localPosition),
        child: child,
      ),
    );
  }
}

/// What a rewind to a step of the agent's does, in a tooltip.
const rewindStepTip = 'The agent forgets what came after this step';

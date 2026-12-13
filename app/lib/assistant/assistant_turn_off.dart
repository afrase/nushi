import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';

/// What the confirm of Turn off says (spec 2.13): what stops, and that
/// nothing is lost.
const turnOffText =
    'Schedules stop and the Assistant place hides. The home, its memory, '
    'list and chat stay, and come back when you turn it on again.';

/// Turns the assistant off once asked (ADR 0168): Settings › Assistant's
/// Turn off… and the place's ⋯ › Turn off assistant… both come here. Ends
/// once the daemon's answer shows ([DaemonAssistant.setAssistant]), so
/// the control that started it stays busy until then; a no ends at once.
/// Nothing is lost, so the action is no destructive one: Turn off has
/// the focus.
Future<void> turnOffAssistant(BuildContext context, Daemon daemon) async {
  final ok = await confirm(
    context,
    'Turn off the assistant?',
    turnOffText,
    'Turn off',
  );
  if (!ok) return;
  await daemon.setAssistant(on: false);
}

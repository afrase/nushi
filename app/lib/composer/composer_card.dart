import 'package:nushi/composer/command_mode.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/theme/theme.dart';

/// The message box's card, with [child]: raised, its edge lit on a phone
/// while [focus] has the keyboard, and with the command box's look while a
/// [command] is written. [roomy] where a row of buttons is under the text.
class BoxCard extends StatelessWidget {
  const new({
    required this.focus,
    required this.command,
    required this.roomy,
    required this.child,
    super.key,
  });

  final FocusNode focus;
  final bool command;
  final bool roomy;
  final Widget child;

  @override
  Widget build(BuildContext context) {
    final t = NushiTheme.of(context).t;
    final touch = TouchTargets.of(context);
    return ListenableBuilder(
      listenable: focus,
      builder: (context, child) => Container(
        decoration: BoxDecoration(
          color: command ? commandBoxLook(t).fill : t.raised,
          borderRadius: BorderRadius.circular(NushiTheme.panel),
          // On a phone, whose keyboard comes and goes, the edge says the
          // box has it.
          border: Border.all(color: touch && focus.hasFocus ? t.focus : t.line),
          // Soft, and softer on a light theme, where a shadow shows more.
          boxShadow: [
            BoxShadow(
              color: t.shadow.withValues(
                alpha: t.brightness == Brightness.dark ? 0.3 : 0.08,
              ),
              blurRadius: 24,
              offset: const Offset(0, 8),
            ),
          ],
        ),
        foregroundDecoration: command ? commandBoxLook(t).ring : null,
        // Roomy, 12 around the text and the row; narrow, the one row's
        // buttons (28, a phone's 44) set its height.
        padding: roomy
            ? const EdgeInsets.fromLTRB(12, 12, 12, 10)
            : EdgeInsets.all(touch ? 6 : 8),
        child: child,
      ),
      child: child,
    );
  }
}

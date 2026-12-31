import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/theme/theme.dart';

/// Provider help opens on hover, tap or keyboard activation. Keep warnings
/// about who can read a credential in the form itself.
class ProviderHelp extends StatelessWidget {
  const new(this.message, {super.key});

  final String message;

  @override
  Widget build(BuildContext context) => Tooltip(
    message: message,
    constraints: const BoxConstraints(maxWidth: 300),
    padding: const EdgeInsets.all(10),
    child: Builder(
      builder: (context) => IconTap(
        Icons.info_outline,
        tooltip: '',
        size: 15,
        padding: 3,
        color: NushiTheme.of(context).t.textMuted,
        onTap: () => context
            .findAncestorStateOfType<TooltipState>()!
            .ensureTooltipVisible(),
      ),
    ),
  );
}

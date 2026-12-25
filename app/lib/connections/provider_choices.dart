import 'package:nushi/connections/provider_kind.dart';
import 'package:nushi/connections/provider_row.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/theme/theme.dart';

/// One of the choices of what to add: a row that opens its form.
class ProviderChoice extends StatelessWidget {
  const new(this.kind, {required this.onPick, super.key, this.apis = true});

  final ProviderKind kind;

  /// Whether the daemon speaks every API (`deshiApisApi`).
  final bool apis;
  final VoidCallback onPick;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    return Tap(
      onTap: onPick,
      radius: 0,
      child: ProviderFrame(
        mark: ProviderMark(kind),
        title: Text(
          kind.title,
          style: theme.ui(t.text, weight: FontWeight.w500),
        ),
        under: Text(
          kind.takes(apis: apis),
          style: theme.ui(t.textMuted, size: 12),
        ),
        end: Icon(Icons.chevron_right, size: 18, color: t.textSecondary),
      ),
    );
  }
}

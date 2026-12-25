import 'package:nushi/connections/provider_row.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/theme/theme.dart';

/// What a model provider can be: each has a form that asks only for what it
/// needs, and is one more choice under Add.
enum ProviderKind {
  anthropic('Anthropic', 'An API key is all it takes.'),
  gateway(
    'Gateway or other server',
    'Its address and a key. It must speak Anthropic’s Messages API.',
  );

  new(this.title, this.takes);

  /// What [c] is.
  factory of(Connection c) => c.baseUrl.isEmpty ? anthropic : gateway;

  final String title;

  /// What it takes to add one.
  final String takes;
}

/// One of the choices of what to add: a row that opens its form.
class ProviderChoice extends StatelessWidget {
  const new(this.kind, {required this.onPick, super.key});

  final ProviderKind kind;
  final VoidCallback onPick;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    return Tap(
      onTap: onPick,
      radius: 0,
      child: ProviderFrame(
        mark: ProviderMark(anthropic: kind == .anthropic),
        title: Text(
          kind.title,
          style: theme.ui(t.text, weight: FontWeight.w500),
        ),
        under: Text(kind.takes, style: theme.ui(t.textMuted, size: 12)),
        end: Icon(Icons.chevron_right, size: 18, color: t.textSecondary),
      ),
    );
  }
}

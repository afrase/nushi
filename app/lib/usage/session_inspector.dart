import 'package:fixnum/fixnum.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/settings/settings_rows.dart';
import 'package:nushi/text/clock.dart';
import 'package:nushi/text/plain_text.dart';
import 'package:nushi/theme/theme.dart';
import 'package:nushi/usage/usage_rows.dart';

part 'session_spend.dart';
part 'spending_totals.dart';

/// One expandable row. The detail is built only when the row is open.
class _Fold extends StatefulWidget {
  const new({
    required this.title,
    required this.trailing,
    required this.body,
    this.note,
    this.share,
  });

  final String title;
  final String trailing;
  final String? note;
  final double? share;
  final WidgetBuilder body;

  @override
  State<_Fold> createState() => _FoldState();
}

class _FoldState extends State<_Fold> {
  bool _expanded = false;
  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Tap(
          onTap: () => setState(() => _expanded = !_expanded),
          padding: const EdgeInsets.symmetric(vertical: 10, horizontal: 6),
          child: Row(
            spacing: 8,
            children: [
              Icon(
                _expanded ? Icons.expand_more : Icons.chevron_right,
                size: 16,
                color: t.textMuted,
              ),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  spacing: 4,
                  children: [
                    Text(
                      widget.title,
                      style: theme.ui(t.text, weight: FontWeight.w600),
                      overflow: TextOverflow.ellipsis,
                    ),
                    if (widget.note case final note?)
                      Text(
                        note,
                        style: theme.ui(t.textMuted, size: 12),
                        overflow: TextOverflow.ellipsis,
                      ),
                    if (widget.share case final share?) _Bar(share),
                  ],
                ),
              ),
              ConstrainedBox(
                constraints: const BoxConstraints(maxWidth: 240),
                child: Text(
                  widget.trailing,
                  style: theme.ui(t.textSecondary, size: 12),
                  overflow: TextOverflow.ellipsis,
                ),
              ),
            ],
          ),
        ),
        if (_expanded)
          Padding(
            padding: const EdgeInsets.only(left: 24, bottom: 10),
            child: widget.body(context),
          ),
      ],
    );
  }
}

class _Bar extends StatelessWidget {
  const new(this.share);

  final double share;

  @override
  Widget build(BuildContext context) {
    final t = NushiTheme.of(context).t;
    return ClipRRect(
      borderRadius: BorderRadius.circular(NushiTheme.pill),
      child: ColoredBox(
        color: t.lifted,
        child: Align(
          alignment: Alignment.centerLeft,
          child: FractionallySizedBox(
            widthFactor: share.clamp(0, 1),
            child: ColoredBox(
              color: t.accent,
              child: const SizedBox(height: 4),
            ),
          ),
        ),
      ),
    );
  }
}

class _Summary extends StatelessWidget {
  const new(this.children);
  final List<Widget> children;

  @override
  Widget build(BuildContext context) => Container(
    padding: const EdgeInsets.all(16),
    margin: const EdgeInsets.only(bottom: 14),
    decoration: BoxDecoration(
      color: NushiTheme.of(context).t.codeBlock,
      borderRadius: BorderRadius.circular(NushiTheme.card),
    ),
    child: Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      spacing: 10,
      children: children,
    ),
  );
}

class _Note extends StatelessWidget {
  const new(this.text);
  final String text;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    return Text(text, style: theme.ui(theme.t.textMuted, size: 12));
  }
}

String _number(Int64 n) => n.toString().replaceAllMapped(
  RegExp(r'(\d)(?=(\d{3})+$)'),
  (m) => '${m[1]},',
);

import 'package:fixnum/fixnum.dart';
import 'package:nushi/controls/plain_tabs.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/settings/settings_rows.dart';
import 'package:nushi/text/clock.dart';
import 'package:nushi/text/plain_text.dart';
import 'package:nushi/theme/theme.dart';
import 'package:nushi/usage/usage_rows.dart';

part 'activity.dart';
part 'capabilities.dart';
part 'retained_context.dart';
part 'session_spend.dart';
part 'spending_totals.dart';

/// The desktop's Context card. Only an explicit press asks for a report.
/// Private text stays out of the report until its own section is opened.
class SessionInspectorButton extends StatelessWidget {
  const new({
    required this.daemon,
    required this.chatId,
    this.side = false,
    super.key,
  });

  final Daemon daemon;
  final String chatId;
  final bool side;

  Future<void> _open(BuildContext context) async {
    Future<InspectSessionResponse> read({
      bool? capabilities,
      Int64? at,
      int? section,
      Int64? offset,
    }) => daemon.client.inspectSession(
      InspectSessionRequest(
        chatId: chatId,
        capabilities: capabilities,
        at: at,
        section: section,
        offset: offset,
      ),
    );
    final snapshot = await read();
    if (!context.mounted) return;
    await showDialog<void>(
      context: context,
      builder: (_) => _Inspector(initial: snapshot, read: read, side: side),
    );
  }

  @override
  Widget build(BuildContext context) => Button(
    label: side ? 'Inspect side chat' : 'Inspect usage and context',
    whole: true,
    onPressed: () => _open(context),
  );
}

enum _Tab { spending, context, capabilities, activity }

typedef _Read = Future<InspectSessionResponse> Function({
  bool? capabilities,
  Int64? at,
  int? section,
  Int64? offset,
});

class _Inspector extends StatefulWidget {
  const new({required this.initial, required this.read, required this.side});

  final InspectSessionResponse initial;
  final _Read read;
  final bool side;

  @override
  State<_Inspector> createState() => _InspectorState();
}

class _InspectorState extends State<_Inspector> {
  late InspectSessionResponse _current = widget.initial;
  InspectSessionResponse? _past;
  _Tab _tab = _Tab.spending;
  Future<InspectSessionResponse>? _inventory;

  void _select(_Tab tab) {
    setState(() {
      _tab = tab;
      if (tab == _Tab.capabilities) {
        _inventory ??= widget.read(at: _current.at, capabilities: true);
      }
    });
  }

  int _generation = 0;

  Future<void> _load([Int64? at]) async {
    final generation = ++_generation;
    final next = await widget.read(at: at);
    if (!mounted || generation != _generation) return;
    setState(() {
      if (at == null) {
        _current = next;
        _inventory = _tab == _Tab.capabilities
            ? widget.read(at: next.at, capabilities: true)
            : null;
      }
      _past = at == null ? null : next;
    });
  }

  @override
  Widget build(BuildContext context) {
    void close() => Navigator.pop(context);
    final shown = _past ?? _current;
    final theme = NushiTheme.of(context);
    return nushiDialog(
      widget.side ? 'Side chat inspector' : 'Session inspector',
      SizedBox(
        height: 540,
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            Wrap(
              alignment: WrapAlignment.spaceBetween,
              crossAxisAlignment: WrapCrossAlignment.center,
              children: [
                SingleChildScrollView(
                  scrollDirection: Axis.horizontal,
                  child: PlainTabs<_Tab>(
                    value: _tab,
                    tabs: [
                      (_Tab.spending, 'Spending'),
                      (_Tab.context, 'Context'),
                      if (_current.hasActivity()) ...[
                        (_Tab.capabilities, 'Capabilities'),
                        (_Tab.activity, 'Activity'),
                      ],
                    ],
                    onChanged: _select,
                  ),
                ),
                Text(
                  'Record ${(_tab == _Tab.context ? shown : _current).at}',
                  style: theme.ui(theme.t.textMuted, size: 12),
                ),
              ],
            ),
            const SizedBox(height: 14),
            Expanded(
              child: switch (_tab) {
                _Tab.context => _Retained(
                  key: ValueKey(shown.at),
                  snapshot: shown,
                  current: _current,
                  read: widget.read,
                  load: _load,
                  back: () => setState(() {
                    _generation++;
                    _past = null;
                  }),
                ),
                _Tab.spending => _Spending(
                  _current,
                  key: ValueKey(_current.at),
                ),
                _Tab.capabilities => _Capabilities(_current, _inventory!),
                _Tab.activity => _Activity(
                  _current.activity,
                  key: ValueKey(_current.at),
                ),
              },
            ),
          ],
        ),
      ),
      [
        Button(label: 'Refresh', onPressed: _load),
        Button(label: 'Done', kind: ButtonKind.primary, onPressed: close),
      ],
      width: 680,
      onClose: close,
    );
  }
}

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

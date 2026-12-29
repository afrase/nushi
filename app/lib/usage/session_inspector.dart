import 'dart:math' show max;

import 'package:fixnum/fixnum.dart';
import 'package:nushi/controls/plain_tabs.dart';
import 'package:nushi/controls/skeleton.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/motion/disclosure.dart';
import 'package:nushi/settings/settings_rows.dart';
import 'package:nushi/text/clock.dart';
import 'package:nushi/text/plain_text.dart';
import 'package:nushi/theme/theme.dart';
import 'package:nushi/usage/usage.dart';
import 'package:nushi/usage/usage_rows.dart' show tabular;

part 'inspector_rows.dart';
part 'retained_context.dart';
part 'server_activity.dart';
part 'session_spend.dart';
part 'session_tools.dart';
part 'spending_totals.dart';

/// The desktop's Context card. Only an explicit press asks for a report.
/// Whole texts stay out of the report until one is opened.
class SessionInspectorButton extends StatelessWidget {
  const new({
    required this.daemon,
    required this.chatId,
    required this.name,
    this.side = false,
    super.key,
  });

  final Daemon daemon;
  final String chatId;

  /// The chat's title, which the dialog says it is about.
  final String name;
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
      builder: (_) =>
          _Inspector(initial: snapshot, read: read, side: side, name: name),
    );
  }

  @override
  Widget build(BuildContext context) => Button(
    label: side ? 'Usage of the side chat' : 'Usage of this chat',
    whole: true,
    onPressed: () => _open(context),
  );
}

enum _Tab { cost, context, tools }

typedef _Read = Future<InspectSessionResponse> Function({
  bool? capabilities,
  Int64? at,
  int? section,
  Int64? offset,
});

/// One chat's usage: what it cost, what fills its context and what it can
/// use. Each tab begins with its answer, and what is behind it is in rows
/// that open.
class _Inspector extends StatefulWidget {
  const new({
    required this.initial,
    required this.read,
    required this.side,
    required this.name,
  });

  final InspectSessionResponse initial;
  final _Read read;
  final bool side;
  final String name;

  @override
  State<_Inspector> createState() => _InspectorState();
}

class _InspectorState extends State<_Inspector> {
  late InspectSessionResponse _current = widget.initial;
  InspectSessionResponse? _past;
  _Tab _tab = _Tab.cost;
  Future<InspectSessionResponse>? _inventory;
  _Order _order = _Order.newest;
  int _refreshes = 0;
  int _shows = 0; // which snapshot was asked for last

  void _select(_Tab tab) {
    setState(() {
      _tab = tab;
      if (tab == _Tab.tools) {
        _inventory ??= widget.read(at: _current.at, capabilities: true);
      }
    });
  }

  Future<void> _refresh() async {
    final refresh = ++_refreshes;
    final show = ++_shows;
    final next = await widget.read();
    if (!mounted || refresh != _refreshes) return;
    setState(() {
      _current = next;
      _inventory = _tab == _Tab.tools
          ? widget.read(at: next.at, capabilities: true)
          : null;
      // One that was asked for meanwhile stays.
      if (show == _shows) _past = null;
    });
  }

  Future<void> _show(Int64 at) async {
    final show = ++_shows;
    final past = await widget.read(at: at);
    if (!mounted || show != _shows) return;
    setState(() => _past = past);
  }

  @override
  Widget build(BuildContext context) {
    final shown = _past ?? _current;
    final theme = NushiTheme.of(context);
    return _dialog(
      context,
      widget.side ? 'Usage of the side chat' : 'Usage of this chat',
      [
        Text(
          plainName(widget.name),
          style: theme.ui(theme.t.textMuted),
          overflow: TextOverflow.ellipsis,
        ),
        const SizedBox(height: 12),
        Row(
          children: [
            Expanded(
              child: Align(
                alignment: AlignmentDirectional.centerStart,
                child: PlainTabs<_Tab>(
                  value: _tab,
                  tabs: [
                    (_Tab.cost, 'Cost'),
                    (_Tab.context, 'Context'),
                    if (_current.hasActivity()) (_Tab.tools, 'Tools'),
                  ],
                  onChanged: _select,
                ),
              ),
            ),
            Button(
              label: 'Refresh',
              kind: ButtonKind.quiet,
              onPressed: _refresh,
            ),
          ],
        ),
        const SizedBox(height: 18),
        Expanded(
          child: switch (_tab) {
            _Tab.cost => _Cost(
              _current,
              order: _order,
              onOrder: (v) => setState(() => _order = v),
            ),
            _Tab.context => _Retained(
              key: ValueKey(shown.at),
              snapshot: shown,
              current: _current,
              read: widget.read,
              load: _show,
              back: () => setState(() {
                _shows++;
                _past = null;
              }),
            ),
            _Tab.tools => _Tools(_current, _inventory!),
          },
        ),
      ],
    );
  }
}

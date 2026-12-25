import 'dart:async';

import 'package:nushi/agents/agents.dart';
import 'package:nushi/connections/connection_form.dart';
import 'package:nushi/controls/menu.dart';
import 'package:nushi/controls/skeleton.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/app_install.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/daemon/restart_daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/native/conventions.dart';
import 'package:nushi/native/native.dart';
import 'package:nushi/settings/account_rows.dart';
import 'package:nushi/settings/settings_rows.dart';
import 'package:nushi/text/plain_text.dart';
import 'package:nushi/theme/theme.dart';

const _title = 'Model servers';
const _about = 'Where Deshi, the agent built into Nushi, gets its models.';

/// Settings › Model providers: the model servers that Deshi, the agent built
/// into Nushi, works with. With none the form to add one shows at once, and
/// one just saved is tested, so a pasted key and Add are all it takes. The
/// daemon keeps them (docs/facts/deshi.md); no key ever comes back here. A
/// daemon from before them ([connectionsApi]) has to restart first.
class ConnectionsPage extends StatelessWidget {
  const new(this.daemon, {super.key});

  final Daemon daemon;

  @override
  Widget build(BuildContext context) => ListenableBuilder(
    listenable: daemon,
    builder: (context, _) =>
        daemon.daemonApi > 0 && daemon.daemonApi < connectionsApi
        ? SettingsGroup(
            title: _title,
            about: _about,
            children: [
              SettingsRow(
                "Restart Nushi's daemon to set up connections.",
                description: daemon.updatesWhenIdle
                    ? 'Nushi will update its daemon when the chats are idle.'
                    : 'The one running is older than the app.',
                descriptionColor: NushiTheme.of(context).t.textMuted,
                control: native.install.restartsDaemon
                    ? RestartDaemonButton(daemon, label: 'Restart now')
                    : null,
              ),
            ],
          )
        : _Connections(daemon),
  );
}

class _Connections extends StatefulWidget {
  const new(this.daemon);

  final Daemon daemon;

  @override
  State<_Connections> createState() => _ConnectionsState();
}

class _ConnectionsState extends State<_Connections> {
  /// As last listed; null until then.
  List<Connection>? _all;

  /// What is wrong with those that can't be used, and with the listing.
  String _broken = '';
  String? _error;

  /// The form: the name of the connection it changes, '' to add one, null
  /// for none.
  String? _form;

  /// Each connection's last test.
  final _tests = <String, _Test>{};

  late final _again = LoadAgain(widget.daemon, () {
    if (mounted) unawaited(_load());
  });

  @override
  void initState() {
    super.initState();
    unawaited(_load(refresh: true));
  }

  @override
  void dispose() {
    _again.cancel();
    super.dispose();
  }

  /// Lists them, with [refresh] in the login shell's environment as it is
  /// now, as Settings › Agents does.
  Future<void> _load({bool refresh = false}) async {
    _again.cancel();
    try {
      final r = await widget.daemon.client.listConnections(
        ListConnectionsRequest(refreshEnvironment: refresh),
      );
      if (!mounted) return;
      setState(() {
        _all = r.connections;
        _broken = r.problem;
        _error = null;
        if (r.connections.isEmpty) _form = '';
      });
    } on Object catch (e) {
      if (!mounted) return;
      setState(() => _error = errorText(e));
      _again.failed(e);
    }
  }

  /// After a change: the list, and the agents, whose chats that couldn't
  /// start may now.
  Future<void> _changed() async {
    listAgents(widget.daemon.client, remembered: true).ignore();
    await _load();
  }

  Future<void> _saved(Connection c) async {
    setState(() {
      _form = null;
      _tests.remove(c.name);
    });
    await _changed();
    if (mounted) unawaited(_test(c));
  }

  /// Tests [c]. A test of it that still runs is of no more interest: its
  /// answer may be of the server [c] had before a change.
  Future<void> _test(Connection c) async {
    final test = _Test(c.modelsUrl);
    setState(() => _tests[c.name] = test);
    TestConnectionResponse said;
    try {
      said = await widget.daemon.client.testConnection(
        TestConnectionRequest(name: c.name),
      );
    } on Object catch (e) {
      said = TestConnectionResponse(problem: errorText(e));
    }
    if (!mounted || _tests[c.name] != test) return;
    setState(() => test.said = said);
    await _load();
  }

  Future<void> _delete(Connection c) async {
    final key = c.hasKey
        ? ' Its key is deleted from your ${conventions.keyring} too.'
        : '';
    if (!await confirm(
          context,
          'Delete ${c.name}?',
          "Deshi's chats on its models can't go on until you pick another "
              'model in them.$key',
          'Delete',
          destructive: true,
        ) ||
        !mounted) {
      return;
    }
    await tryOrShow(context, () async {
      await widget.daemon.client.deleteConnection(
        DeleteConnectionRequest(name: c.name),
      );
      _tests.remove(c.name);
      if (_form == c.name) _form = null;
      await _changed();
    });
  }

  @override
  Widget build(BuildContext context) {
    final t = NushiTheme.of(context).t;
    final all = _all;
    if (all == null && _error == null) return const _Loading();
    final form = _form;
    return Column(
      mainAxisSize: MainAxisSize.min,
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        if (_error != null || _broken.isNotEmpty || (all?.isNotEmpty ?? false))
          SettingsGroup(
            title: _title,
            about: _about,
            actions: [
              if (form != '' && all != null)
                Button(
                  label: 'Add a connection',
                  icon: Icons.add,
                  onPressed: () => setState(() => _form = ''),
                ),
            ],
            children: [
              if (_error case final e?)
                SettingsRow(
                  "Couldn't list the connections",
                  description: e,
                  descriptionColor: t.crashed,
                  control: Button(label: 'Try again', onPressed: _load),
                ),
              for (final c in all ?? const <Connection>[]) _row(t, c),
              if (_broken.isNotEmpty)
                SettingsRow(
                  'Some connections can’t be used',
                  description:
                      '$_broken\nAdd one again under its name to mend it.',
                  descriptionColor: t.needs,
                ),
            ],
          ),
        if (form != null && all != null)
          ConnectionForm(
            key: ValueKey('connection-form-$form'),
            client: widget.daemon.client,
            from: all.where((c) => c.name == form).firstOrNull,
            taken: {for (final c in all) c.name},
            onSaved: _saved,
            onRefused: _load,
            onCancel: all.isEmpty ? null : () => setState(() => _form = null),
          ),
      ],
    );
  }

  Widget _row(Tokens t, Connection c) {
    final last = _tests[c.name];
    // One of another address says nothing of this one.
    final test = last?.asked == c.modelsUrl ? last : null;
    final said = test?.said;
    final running = test != null && said == null;
    final key = c.keyEnv.isNotEmpty
        ? 'key from ${c.keyEnv}'
        : c.hasKey
        ? 'key in your ${conventions.keyring}'
        : 'no key';
    return AccountRow(
      key: ValueKey('connection-${c.name}'),
      icon: Icons.dns_outlined,
      title: c.name,
      lines: [
        (serverOf(c), t.textMuted),
        ('${counted(c.models, 'model')}, $key', t.textMuted),
        if (running) ('Asking ${c.modelsUrl}', t.textMuted),
        if (said != null) ...[
          // A refusal's words may name the address already.
          if (!said.problem.contains(c.modelsUrl))
            ('Asked ${c.modelsUrl}', t.textMuted),
          if (said.problem.isNotEmpty)
            (said.problem, t.crashed)
          else if (said.models > 0)
            ('Works, ${counted(said.models, 'model')}', t.done)
          else
            ('Works, but it lists no models. Add their ids', t.needs),
          if (said.noList && c.typed.isEmpty)
            ('If it keeps no list, add its model ids', t.textMuted)
          else if (said.noList)
            ('You can still pick the ids you added', t.textMuted),
        ],
      ],
      action: Button(
        label: 'Test',
        runningLabel: 'Testing…',
        running: running,
        onPressed: running ? null : () => _test(c),
      ),
      more: [
        MenuEntry(
          'Change…',
          icon: Icons.edit_outlined,
          onPick: () => setState(() => _form = c.name),
        ),
        MenuEntry(
          'Delete…',
          icon: Icons.delete_outline,
          danger: true,
          onPick: () => _delete(c),
          running: 'Deleting ${c.name}…',
        ),
      ],
    );
  }
}

/// A test of a connection: the address it asks, and what came of it, null
/// while it runs.
class _Test {
  new(this.asked);

  final String asked;
  TestConnectionResponse? said;
}

/// The list on its way: two rows as skeletons.
class _Loading extends StatelessWidget {
  const new();

  @override
  Widget build(BuildContext context) => Semantics(
    label: 'Loading the connections',
    child: SettingsGroup(
      title: _title,
      about: _about,
      children: [
        for (final width in [0.3, 0.22])
          Padding(
            padding: const EdgeInsets.symmetric(vertical: 9, horizontal: 14),
            child: Shimmer(
              child: Row(
                spacing: 12,
                children: [
                  const Skeleton.block(
                    width: 30,
                    height: 30,
                    radius: NushiTheme.control,
                  ),
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.stretch,
                      children: [
                        Skeleton.line(widthFactor: width),
                        Skeleton.line(widthFactor: width + 0.2, size: 12),
                        Skeleton.line(widthFactor: width + 0.1, size: 12),
                      ],
                    ),
                  ),
                ],
              ),
            ),
          ),
      ],
    ),
  );
}

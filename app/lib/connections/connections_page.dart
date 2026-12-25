import 'dart:async';

import 'package:nushi/agents/agents.dart';
import 'package:nushi/connections/connection_form.dart';
import 'package:nushi/connections/deshi_instructions.dart';
import 'package:nushi/connections/provider_checks.dart';
import 'package:nushi/connections/provider_choices.dart';
import 'package:nushi/connections/provider_row.dart';
import 'package:nushi/controls/menu.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/app_install.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/daemon/restart_daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/native/conventions.dart';
import 'package:nushi/native/native.dart';
import 'package:nushi/settings/settings_file.dart'
    show deshiApisApi, deshiPromptApi;
import 'package:nushi/settings/settings_rows.dart';
import 'package:nushi/theme/theme.dart';

const _title = 'Provider and gateway';

/// In the title's line in place of Add: the line keeps its height, so nothing
/// under it moves as Add comes and goes.
const Widget _room = SizedBox.shrink();

/// The page's line under its title.
const providersAbout =
    'Deshi, the agent built into Nushi, gets its models here. The other '
    'agents use their own.';

/// Settings › Model providers: the servers that Deshi, the agent built into
/// Nushi, gets its models from, and how each is. Every one is asked for its
/// models once as the page opens, side by side, so how they are is true
/// without a press. Add asks what to add ([ProviderKind]), and with none yet
/// the choices show at once. The daemon keeps them, as connections
/// (docs/facts/deshi.md); no key ever comes back here. Under them are the
/// instructions every new chat with Deshi begins with. A daemon from before
/// either ([connectionsApi], [deshiPromptApi]) has to restart first.
class ConnectionsPage extends StatelessWidget {
  const new(this.daemon, {super.key});

  final Daemon daemon;

  @override
  Widget build(BuildContext context) => ListenableBuilder(
    listenable: daemon,
    builder: (context, _) =>
        daemon.daemonApi > 0 && daemon.daemonApi < connectionsApi
        ? _Older(daemon, title: _title, to: 'set up model providers')
        : _Providers(daemon),
  );
}

/// The group [title] with a daemon from before it: what it takes [to] use
/// it.
class _Older extends StatelessWidget {
  const new(this.daemon, {required this.title, required this.to});

  final Daemon daemon;
  final String title;
  final String to;

  @override
  Widget build(BuildContext context) => SettingsGroup(
    title: title,
    children: [
      SettingsRow(
        "Restart Nushi's daemon to $to.",
        description: daemon.updatesWhenIdle
            ? 'Nushi will update its daemon when the chats are idle.'
            : 'The one running is older than the app.',
        descriptionColor: NushiTheme.of(context).t.textMuted,
        control: native.install.restartsDaemon
            ? RestartDaemonButton(daemon, label: 'Restart now')
            : null,
      ),
    ],
  );
}

class _Providers extends StatefulWidget {
  const new(this.daemon);

  final Daemon daemon;

  @override
  State<_Providers> createState() => _ProvidersState();
}

class _ProvidersState extends State<_Providers> {
  late final _checks = ProviderChecks.of(widget.daemon);

  /// As last listed, by an earlier visit until this one has its own; null
  /// before any.
  List<Connection>? get _all => _checks.listed;

  /// Whether this visit's list, or why there is none, is here.
  bool _listed = false;

  /// What is wrong with those that can't be used, and with the listing.
  String _broken = '';
  String? _error;

  /// What stands open: the choice of what to add, the form that adds one of
  /// a kind, or the one that changes the provider of a name. One at a time.
  bool _choosing = false;
  ProviderKind? _adding;
  String? _changing;

  /// The address each provider was asked at during this visit.
  final _asked = <String, String>{};

  late final _again = LoadAgain(widget.daemon, () {
    if (mounted) unawaited(_load());
  });

  @override
  void initState() {
    super.initState();
    _checks.addListener(_heard);
    unawaited(_load(refresh: true));
  }

  @override
  void dispose() {
    _checks.removeListener(_heard);
    _again.cancel();
    super.dispose();
  }

  void _heard() => setState(() {});

  void _open({bool choosing = false, ProviderKind? adding, String? changing}) {
    setState(() {
      _choosing = choosing;
      _adding = adding;
      _changing = changing;
    });
    if (!choosing && adding == null) return;
    // What opens is at the page's top, which may be scrolled away.
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (mounted) Scrollable.ensureVisible(context);
    });
  }

  /// Lists them, with [refresh] in the login shell's environment as it is
  /// now, as Settings › Agents does, and asks those that this visit hasn't
  /// asked where they are now.
  Future<void> _load({bool refresh = false}) async {
    _again.cancel();
    try {
      final r = await widget.daemon.client.listConnections(
        ListConnectionsRequest(refreshEnvironment: refresh),
      );
      if (!mounted) return;
      setState(() {
        _checks
          ..listed = r.connections
          ..prompt = r.prompt
          ..deshisPrompt = r.deshisPrompt;
        _listed = true;
        _broken = r.problem;
        _error = null;
      });
      for (final c in r.connections) {
        if (_asked[c.name] != c.modelsUrl) unawaited(_check(c, all: true));
      }
    } on Object catch (e) {
      if (!mounted) return;
      setState(() {
        _error = errorText(e);
        _listed = true;
      });
      _again.failed(e);
    }
  }

  /// Asks [c]'s server: with [all] the others', else after a change or, as
  /// [pressed], from its menu.
  Future<void> _check(
    Connection c, {
    bool all = false,
    bool pressed = false,
  }) async {
    _asked[c.name] = c.modelsUrl;
    final error = await _checks.check(c, all: all, pressed: pressed);
    if (error == null || !mounted) return;
    if (daemonGone(error)) {
      _asked.remove(c.name); // asked again once the daemon is back
      _again.failed(error);
    } else {
      await _load(); // it may be gone, or another by now
    }
  }

  /// After a change: the list, and the agents, whose chats that couldn't
  /// start may now.
  Future<void> _changed() async {
    listAgents(widget.daemon.client, remembered: true).ignore();
    if (mounted) await _load();
  }

  Future<void> _saved(Connection c) async {
    final all = _all ?? const <Connection>[];
    _checks.listed = [
      for (final o in all)
        if (o.name == c.name) c else o,
      if (all.every((o) => o.name != c.name)) c,
    ];
    _checks.forget(c.name);
    if (mounted) {
      _open(); // nothing
      unawaited(_check(c));
    }
    await _changed();
  }

  /// After a change of [name] that was refused: some of it may be made all
  /// the same, and a check it cut off gave no answer.
  Future<void> _refused(String name) async {
    _asked.remove(name);
    if (mounted) await _load();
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
      _checks.changing(c.name);
      try {
        await widget.daemon.client.deleteConnection(
          DeleteConnectionRequest(name: c.name),
        );
      } on Object {
        unawaited(_refused(c.name));
        rethrow;
      }
      // Gone at once, not once the list is here again.
      _checks.listed = [
        for (final o in _all ?? const <Connection>[])
          if (o.name != c.name) o,
      ];
      _asked.remove(c.name);
      if (_changing == c.name) _changing = null;
      _checks.forget(c.name);
      unawaited(_changed());
    });
  }

  @override
  Widget build(BuildContext context) {
    final t = NushiTheme.of(context).t;
    final all = _all;
    final rows = [
      if (_error case final e?)
        SettingsRow(
          "Couldn't list the providers",
          description: e,
          descriptionColor: t.crashed,
          control: Button(label: 'Try again', onPressed: _load),
        ),
      for (final c in all ?? const <Connection>[]) ...[
        _row(c),
        if (_changing == c.name) _form(ProviderKind.of(c), from: c),
      ],
      if (_broken.isNotEmpty)
        SettingsRow(
          'Some providers can’t be used',
          description:
              '$_broken\nAdd one again under its name, in More options, to '
              'mend it.',
          descriptionColor: t.needs,
        ),
    ];
    final none = all?.isEmpty ?? false;
    final adding = all == null ? null : _adding;
    final choosing = adding == null && (_choosing || none);
    // Add and Cancel at one place.
    final actions = [
      _room,
      if (choosing && !none)
        Button(label: 'Cancel', onPressed: _open)
      else if (adding == null && !choosing && all != null)
        Button(
          label: 'Add',
          icon: Icons.add,
          onPressed: () => _open(choosing: true),
        ),
    ];
    return Column(
      mainAxisSize: MainAxisSize.min,
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        if (all == null && _error == null) const _Loading(),
        if (adding != null || choosing)
          SettingsGroup(
            title: _title,
            about: choosing ? 'What do you want to add?' : null,
            actions: actions,
            children: [
              if (adding != null)
                _form(adding)
              else
                for (final k in ProviderKind.values)
                  ProviderChoice(k, onPick: () => _open(adding: k)),
            ],
          ),
        if (rows.isNotEmpty)
          SettingsGroup(
            title: adding != null || choosing ? null : _title,
            actions: actions,
            children: rows,
          ),
        if (widget.daemon.daemonApi case > 0 && < deshiPromptApi)
          _Older(
            widget.daemon,
            title: 'Instructions',
            to: 'give Deshi instructions of your own',
          )
        else
          DeshiInstructions(
            widget.daemon,
            // A daemon that doesn't tell Deshi's own text can't change it.
            deshis: switch (widget.daemon.daemonApi) {
              > 0 && < deshiApisApi => null,
              _ => _checks.deshisPrompt,
            },
            nushis: _checks.prompt,
          ),
      ],
    );
  }

  /// The form that adds one of [kind], or changes [from].
  Widget _form(ProviderKind kind, {Connection? from}) {
    final all = _all ?? const <Connection>[];
    return ConnectionForm(
      key: ValueKey('connection-form-${from?.name ?? kind}'),
      kind: kind,
      client: widget.daemon.client,
      from: from,
      taken: {for (final c in all) c.name},
      onSaving: _checks.changing,
      onSaved: _saved,
      onRefused: _refused,
      onBack: from == null ? () => _open(choosing: true) : null,
      onCancel: all.isEmpty ? null : _open,
    );
  }

  Widget _row(Connection c) => ProviderRow(
    c,
    key: ValueKey('connection-${c.name}'),
    found: _checks.found(c),
    // Before this visit's list is here none is asked yet, but all will be.
    checking: !_listed || _checks.checking(c),
    more: [
      MenuEntry(
        'Check again',
        icon: Icons.refresh,
        // design: the row itself says Checking
        onPick: () => unawaited(_check(c, pressed: true)),
      ),
      MenuEntry(
        'Change…',
        icon: Icons.edit_outlined,
        onPick: () => _open(changing: c.name),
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

/// The list on its way: two rows as skeletons.
class _Loading extends StatelessWidget {
  const new();

  @override
  Widget build(BuildContext context) => Semantics(
    label: 'Loading the providers',
    child: const SettingsGroup(
      title: _title,
      actions: [_room],
      children: [ProviderSkeleton(width: 0.3), ProviderSkeleton(width: 0.22)],
    ),
  );
}

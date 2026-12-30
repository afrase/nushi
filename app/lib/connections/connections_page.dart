import 'dart:async';

import 'package:nushi/agents/agents.dart';
import 'package:nushi/connections/chatgpt.dart';
import 'package:nushi/connections/connection_form.dart';
import 'package:nushi/connections/deshi_instructions.dart';
import 'package:nushi/connections/page_parts.dart';
import 'package:nushi/connections/provider_checks.dart';
import 'package:nushi/connections/provider_choices.dart';
import 'package:nushi/connections/provider_kind.dart';
import 'package:nushi/connections/provider_row.dart';
import 'package:nushi/controls/menu.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/native/conventions.dart';
import 'package:nushi/settings/settings_file.dart'
    show
        deshiApisApi,
        deshiProjectInstructionsApi,
        deshiPromptApi,
        deshiPruningApi;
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
/// the choices show at once. One uses the user's ChatGPT plan and has a sign-in
/// in place of a form (chatgpt.dart). The daemon keeps them, as connections
/// (docs/facts/deshi.md); no key ever comes back here. Below the providers
/// are switches for model lookup and chat context, then the system prompt
/// for new Deshi chats. Older daemons may need a restart first.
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
            children: [OlderDaemonRow(daemon, to: 'set up model providers')],
          )
        : _Providers(daemon),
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
  late final _plan = ChatGptSignIn.of(widget.daemon);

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

  /// The daemon that was last asked for the list, by its API and its build.
  late (int, String) _of = _daemonNow;

  (int, String) get _daemonNow =>
      (widget.daemon.daemonApi, widget.daemon.daemonBuild);

  late final _again = LoadAgain(widget.daemon, () {
    if (mounted) unawaited(_load());
  });

  @override
  void initState() {
    super.initState();
    _checks.addListener(_heard);
    _plan.addListener(_heard);
    widget.daemon.addListener(_restarted);
    unawaited(_load(refresh: true));
  }

  @override
  void dispose() {
    _checks.removeListener(_heard);
    _plan.removeListener(_heard);
    widget.daemon.removeListener(_restarted);
    _again.cancel();
    super.dispose();
  }

  void _heard() => setState(() {});

  /// Another daemon answers now, which may say more of the providers, and has
  /// prompts of its own.
  void _restarted() {
    if (_of != _daemonNow) unawaited(_load(refresh: true));
  }

  /// Whether a daemon of [api] knows every API and what came with them; one
  /// not asked yet is taken for this app's own.
  static bool _knowsApis(int api) => api == 0 || api >= deshiApisApi;

  bool get _apis => _knowsApis(widget.daemon.daemonApi);

  bool get _plans => switch (widget.daemon.daemonApi) {
    0 => true,
    final api => api >= chatGptApi,
  };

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
    final of = _of = _daemonNow;
    try {
      final r = await widget.daemon.client.listConnections(
        ListConnectionsRequest(refreshEnvironment: refresh),
      );
      if (!mounted || of != _of) return; // the newer one is asked too
      setState(() {
        _checks
          ..listed = r.connections
          ..listedApi = of.$1
          ..prompt = r.prompt
          ..deshisPrompt = r.deshisPrompt
          ..templateFields = r.templateFields;
        _listed = true;
        _broken = r.problem;
        _error = null;
      });
      for (final c in r.connections) {
        if (_asked[c.name] != c.modelsUrl) unawaited(_check(c, all: true));
      }
    } on Object catch (e) {
      if (!mounted || of != _of) return;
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
    if (!mounted) return;
    if (error == null) {
      // The form that stands open offers the models just listed.
      if (_changing == c.name) await _load();
    } else if (daemonGone(error)) {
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

  /// After [c] was added or changed, by the form that stands open unless
  /// [close] is false.
  Future<void> _saved(Connection c, {bool close = true}) async {
    final all = _all ?? const <Connection>[];
    _checks.listed = [
      for (final o in all)
        if (o.name == c.name) c else o,
      if (all.every((o) => o.name != c.name)) c,
    ];
    _checks.forget(c.name);
    if (mounted) {
      if (close) _open(); // nothing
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

  /// Signs in to ChatGPT for the provider [name], a new one if there is none.
  Future<void> _signIn(String name) async {
    final first = (_all ?? const <Connection>[]).every((c) => c.name != name);
    final window = Navigator.of(context, rootNavigator: true);
    final c = await _plan.start(name);
    if (c == null) return;
    unawaited(_saved(c, close: _choosing));
    // Said wherever the user is by then: the browser may have taken a while.
    if (first && c.chatGpt.signedIn && window.mounted) {
      await sayOnPlan(window.context, c);
    }
  }

  Future<void> _signOut(Connection c) => tryOrShow(context, () async {
    _checks.changing(c.name);
    try {
      await widget.daemon.client.signOutChatGPT(
        SignOutChatGPTRequest(name: c.name),
      );
    } finally {
      _checks.forget(c.name);
      unawaited(_refused(c.name)); // asked anew: it says that nobody is
    }
  });

  Future<void> _delete(Connection c) async {
    final key = c.hasChatGpt()
        ? ' You are signed out of ChatGPT too.'
        : c.hasKey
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
      if (all == null && _error == null) ...[
        Semantics(
          label: 'Loading the providers',
          child: const ProviderSkeleton(width: 0.3),
        ),
        const ProviderSkeleton(width: 0.22),
      ],
      if (_apis) ...[
        ProviderSwitchRow(widget.daemon, 'deshi.modelsDev'),
        if (widget.daemon.daemonApi case > 0 && < deshiPruningApi)
          OlderDaemonRow(widget.daemon, to: 'let Deshi trim old tool results')
        else
          ProviderSwitchRow(widget.daemon, 'deshi.pruneContext'),
        if (widget.daemon.daemonApi case > 0 && < deshiProjectInstructionsApi)
          OlderDaemonRow(
            widget.daemon,
            to: 'change Deshi’s project instructions',
          )
        else
          ProviderSwitchRow(widget.daemon, 'deshi.projectInstructions'),
      ] else
        OlderDaemonRow(
          widget.daemon,
          to: "use OpenAI's APIs and change Deshi's system prompt",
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
        if (adding != null || choosing)
          SettingsGroup(
            title: _title,
            about: choosing ? 'What do you want to add?' : null,
            actions: actions,
            children: [
              if (adding != null)
                _form(adding)
              else ...[
                if (_plans)
                  if (planName({
                        for (final c in all ?? const <Connection>[]) c.name,
                      })
                      case final name)
                    ChatGptChoice(
                      _plan,
                      name,
                      onContinue: () => unawaited(_signIn(name)),
                    ),
                for (final k in ProviderKind.values)
                  if (_apis || k != .openai)
                    ProviderChoice(
                      k,
                      apis: _apis,
                      onPick: () => _open(adding: k),
                    ),
              ],
            ],
          ),
        SettingsGroup(
          title: adding != null || choosing ? null : _title,
          actions: actions,
          children: rows,
        ),
        if (widget.daemon.daemonApi case > 0 && < deshiPromptApi)
          SettingsGroup(
            title: 'Instructions',
            children: [
              OlderDaemonRow(
                widget.daemon,
                to: 'give Deshi instructions of your own',
              ),
            ],
          )
        else
          DeshiInstructions(
            widget.daemon,
            deshis: _apis ? _checks.deshisPrompt : null,
            nushis: _checks.prompt,
            fields: _checks.templateFields,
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
      // A list of the daemon before says of each that it has Messages, which
      // nobody chose: the form goes by it until the new one's is here.
      apis: _apis && (from == null || _knowsApis(_checks.listedApi)),
      listing: from != null && (!_listed || _checks.checking(from)),
      unlisted: from != null && _checks.unlisted(from),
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
    help: chatGptHelp(
      context,
      _plan,
      c,
      state: _checks.found(c)?.stateOf(c),
      onContinue: () => unawaited(_signIn(c.name)),
    ),
    more: [
      MenuEntry(
        'Check again',
        icon: Icons.refresh,
        // design: the row itself says Checking
        onPick: () => unawaited(_check(c, pressed: true)),
      ),
      if (c.hasChatGpt())
        ...chatGptMenu(context, c, onSignOut: () => _signOut(c))
      else
        MenuEntry(
          'Change…',
          icon: Icons.edit_outlined,
          onPick: () {
            _open(changing: c.name);
            // design: the form shows at once, its models with the answer
            unawaited(_load());
          },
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

import 'dart:async';

import 'package:nushi/connections/provider_kind.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/motion/motion.dart';
import 'package:nushi/native/conventions.dart';

/// How a model provider is, as its row says it.
enum ProviderState {
  connected('Connected'),
  keyRefused('Key refused'),
  cantConnect("Can't connect"),

  /// It answered, but with a refusal that isn't about the key.
  notWorking('Not working'),
  busy('Busy'),
  noKey('No key'),

  /// It has a sign-in in place of a key, and none that holds.
  signInNeeded('Sign-in needed'),
  noModels('No models listed'),

  /// Nushi's daemon gave no answer about it, so nothing is known of it.
  notChecked('Not checked');

  new(this.words);

  final String words;
}

/// What a check found of the provider at [asked]: the server's answer, or
/// [error], why the daemon gave none.
class Found {
  const new(this.asked, {this.said, this.error = ''});

  final String asked;
  final TestConnectionResponse? said;
  final String error;

  /// How [c] is by it.
  ProviderState stateOf(Connection c) => switch (said) {
    null => .notChecked,
    TestConnectionResponse(problem: '', :final models) =>
      models > 0 ? .connected : .noModels,
    TestConnectionResponse(noList: true) => .noModels,
    TestConnectionResponse(failure: 'no_key' || 'key_refused')
        when c.hasChatGpt() =>
      .signInNeeded,
    TestConnectionResponse(failure: 'no_key') => .noKey,
    TestConnectionResponse(failure: 'key_refused') =>
      c.hasKey || c.keyEnv.isNotEmpty || c.headers ? .keyRefused : .noKey,
    TestConnectionResponse(failure: 'busy') => .busy,
    TestConnectionResponse(failure: 'failed') => .notWorking,
    _ => .cantConnect,
  };

  /// The server's own words, or the daemon's; empty when it said nothing.
  String get words => said?.problem ?? error;

  /// What to do about it; empty when [c] is well.
  String adviceFor(Connection c) => switch (stateOf(c)) {
    .connected => '',
    .signInNeeded when c.chatGpt.signedIn && said?.failure == 'no_key' =>
      'If your ${conventions.keyring} is locked, unlock it, then choose '
          'Check again.',
    .signInNeeded => '',
    .keyRefused when c.keyEnv.isNotEmpty =>
      'Check the key in ${c.keyEnv}, or choose Change… to paste one.',
    .keyRefused when !c.hasKey => 'Check its headers in connections.json.',
    .keyRefused => 'Choose Change… to paste another key.',
    .noKey when c.keyEnv.isNotEmpty =>
      'Set ${c.keyEnv} for your login shell, or choose Change… to paste a '
          'key.',
    .noKey when c.hasKey =>
      'Unlock your ${conventions.keyring}, then choose Check again.',
    .noKey => 'Choose Change… to paste a key.',
    .busy => 'Wait a little, then choose Check again.',
    // Used-up credit, or a request the server doesn't take: its words say.
    .notWorking =>
      ProviderKind.of(c) != .gateway
          ? 'Fix that, then choose Check again.'
          : 'Fix that, or its address if it is wrong, then choose Check again.',
    .cantConnect when ProviderKind.of(c) != .gateway =>
      'Check your network, then choose Check again.',
    .cantConnect =>
      'Check that the server runs and that its address is right, then '
          'choose Check again.',
    .noModels when c.hasChatGpt() => 'Choose Check again later.',
    .noModels when c.typed.isNotEmpty =>
      'You can still pick the models you added.',
    .noModels =>
      'If its address is right, choose Change… and add the ids of its '
          'models.',
    .notChecked => 'Choose Check again.',
  };
}

/// A question on its way to the provider at [address]; no [answer] is
/// waited for once the provider is about to change.
class _Ask {
  new(this.address);

  final String address;
  Future<Object?>? answer;
}

/// The checks of a daemon's model providers, kept while the app runs: a
/// page opened again shows what was found before until it has asked anew,
/// and an answer that comes after the page is gone isn't lost.
class ProviderChecks extends ChangeNotifier {
  factory of(Daemon daemon) => _all[daemon] ??= ProviderChecks._(daemon);

  new _(this._daemon);

  static final _all = Expando<ProviderChecks>('model providers');

  final Daemon _daemon;
  final _found = <String, Found>{};
  final _asking = <String, _Ask>{};

  /// The providers as last listed, with what was added, changed or deleted
  /// since.
  List<Connection>? listed;

  /// The API of the daemon that [listed] them; 0 when it wasn't known.
  int listedApi = 0;

  /// What Nushi adds to the system prompt of new Deshi chats, and Deshi's own
  /// text before it, as they came with them; empty before.
  String prompt = '';
  String deshisPrompt = '';
  List<DeshiTemplateField> templateFields = const [];

  /// What was last found of [c], if it was asked where it is now.
  Found? found(Connection c) =>
      _found[c.name]?.asked == c.modelsUrl ? _found[c.name] : null;

  /// Whether no answer of [c]'s server says which models it has.
  bool unlisted(Connection c) => switch (found(c)?.stateOf(c)) {
    .connected || .noModels => false,
    _ => true,
  };

  /// Whether [c] is being asked.
  bool checking(Connection c) => _asking[c.name]?.address == c.modelsUrl;

  /// Asks [c]'s server for its models. Only the newest check of a provider
  /// counts: an earlier one may be of the server or the key it had before.
  /// [all] of them are being asked, so the shell's environment is as the
  /// list just read it, and one still under way will do. A [pressed] one
  /// shows for a moment, however quick the answer. Gives the error when the
  /// daemon had no answer.
  Future<Object?> check(
    Connection c, {
    bool all = false,
    bool pressed = false,
  }) {
    final now = _asking[c.name];
    if (all && checking(c) && now?.answer != null) return now!.answer!;
    final ask = _asking[c.name] = _Ask(c.modelsUrl);
    final answer = ask.answer = _ask(c, ask, recent: all, pressed: pressed);
    notifyListeners();
    return answer;
  }

  Future<Object?> _ask(
    Connection c,
    _Ask ask, {
    required bool recent,
    required bool pressed,
  }) async {
    final shown = pressed
        ? Future<void>.delayed(Waits.refreshShown)
        : Future<void>.value();
    Found? found;
    Object? error;
    try {
      final said = await _daemon.client.testConnection(
        TestConnectionRequest(name: c.name, recentEnvironment: recent),
      );
      found = Found(ask.address, said: said);
    } on Object catch (e) {
      error = e;
      // A daemon that is away says nothing of the server.
      if (!daemonGone(e)) found = Found(ask.address, error: errorText(e));
    }
    await shown;
    if (_asking[c.name] != ask) return null;
    _asking.remove(c.name);
    if (found != null) _found[c.name] = found;
    notifyListeners();
    return error;
  }

  /// Before the provider [name] changes or goes: the answer on its way is
  /// of no more interest, and the daemon ends a check it cuts off with an
  /// error that says nothing of the server.
  void changing(String name) {
    if (_asking[name] case final ask?) _asking[name] = _Ask(ask.address);
  }

  /// Nothing is known of [name] any more: it changed, or it is gone.
  void forget(String name) {
    _found.remove(name);
    _asking.remove(name);
    notifyListeners();
  }
}

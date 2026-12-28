import 'dart:async';

import 'package:connectrpc/connect.dart';
import 'package:nushi/connections/provider_checks.dart';
import 'package:nushi/connections/provider_row.dart';
import 'package:nushi/controls/menu.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/theme/theme.dart';
import 'package:nushi/web/web_page.dart' show openLinkOrSay;

// All that the app knows of ChatGPT: a model provider that uses the user's
// ChatGPT plan in place of a key ([Connection.chatGpt]). OpenAI says how a
// program has to name the plan, the button and the page of its usage.

/// The daemon's API with SignInChatGPT and SignOutChatGPT: below it the plan
/// isn't offered.
const chatGptApi = 195;

const _continue = 'Continue with ChatGPT';

/// Where [c]'s models come from, in short.
String planPlace(Connection c) => [
  'ChatGPT plan',
  if (c.chatGpt.email.isNotEmpty) c.chatGpt.email,
].join(', ');

/// A name for a new one that none of [taken] has.
String planName(Set<String> taken) {
  var name = 'chatgpt';
  for (var n = 2; taken.contains(name); n++) {
    name = 'chatgpt-$n';
  }
  return name;
}

/// The sign-in to ChatGPT of a daemon, one at a time. It waits for the user's
/// browser, and goes on when the page that began it is gone.
class ChatGptSignIn extends ChangeNotifier {
  factory of(Daemon daemon) => _all[daemon] ??= ChatGptSignIn._(daemon);

  new _(this._daemon);

  static final _all = Expando<ChatGptSignIn>('ChatGPT sign-in');

  final Daemon _daemon;
  CancelableSignal? _signal;
  (String, String)? _problem;

  /// The provider that it is for, while one waits.
  String? waiting;

  /// What is wrong with the last one, if it was for the provider [name].
  String problemOf(String name) => switch (_problem) {
    (final of, final words) when of == name => words,
    _ => '',
  };

  /// Signs in for the provider [name], which is made if there is none. Gives
  /// it, or null when that came to nothing ([problemOf]) or was cancelled.
  Future<Connection?> start(String name) async {
    if (waiting != null) return null;
    final signal = _signal = CancelableSignal();
    waiting = name;
    _problem = null;
    notifyListeners();
    try {
      final r = await _daemon.client.signInChatGPT(
        SignInChatGPTRequest(name: name),
        signal: signal,
      );
      if (r.problem.isNotEmpty) _problem = (name, r.problem);
      return r.connection;
    } on Object catch (e) {
      final cancelled = e is ConnectException && e.code == Code.canceled;
      if (!cancelled) _problem = (name, errorText(e));
      return null;
    } finally {
      _signal = null;
      waiting = null;
      notifyListeners();
    }
  }

  void cancel() => _signal?.cancel();
}

/// The choice to add a provider that uses the user's plan. Its button signs
/// in at once, as there is nothing to fill in.
class ChatGptChoice extends StatelessWidget {
  const new(this.signIn, this.name, {required this.onContinue, super.key});

  final ChatGptSignIn signIn;

  /// The name that the new one gets.
  final String name;
  final VoidCallback onContinue;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final waiting = signIn.waiting == name;
    final problem = signIn.problemOf(name);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        ProviderFrame(
          mark: const ProviderMark(.openai),
          title: Text(
            'ChatGPT plan',
            style: theme.ui(t.text, weight: FontWeight.w500),
          ),
          under: Text(
            waiting ? _inBrowser : 'Your ChatGPT plan, with no API key.',
            style: theme.ui(t.textMuted, size: 12),
          ),
          end: _button(signIn, name, onContinue),
        ),
        if (problem.isNotEmpty)
          Padding(
            padding: const EdgeInsets.only(
              left: ProviderFrame.indent,
              right: 14,
              bottom: 10,
            ),
            child: Text(problem, style: theme.ui(t.crashed, size: 12)),
          ),
      ],
    );
  }
}

const _inBrowser = 'Continue in your browser.';

Widget _button(ChatGptSignIn signIn, String name, VoidCallback onContinue) =>
    signIn.waiting == name
    ? Button(label: 'Cancel', onPressed: signIn.cancel)
    : Button(
        label: _continue,
        onPressed: signIn.waiting == null ? onContinue : null,
      );

/// What helps under the row of [c]: the way to sign in again when it is in a
/// [state] that needs it, and how that goes. Null for nothing, and for a
/// provider with a key.
Widget? chatGptHelp(
  BuildContext context,
  ChatGptSignIn signIn,
  Connection c, {
  required ProviderState? state,
  required VoidCallback onContinue,
}) {
  if (!c.hasChatGpt()) return null;
  final waiting = signIn.waiting == c.name;
  final problem = signIn.problemOf(c.name);
  final out = state == .signInNeeded;
  if (!waiting && !out && problem.isEmpty) return null;
  final theme = NushiTheme.of(context);
  final t = theme.t;
  return Column(
    crossAxisAlignment: CrossAxisAlignment.start,
    spacing: 6,
    children: [
      if (waiting)
        Text(_inBrowser, style: theme.ui(t.textMuted, size: 12))
      else if (problem.isNotEmpty)
        Text(problem, style: theme.ui(out ? t.crashed : t.needs, size: 12)),
      if (waiting || out) _button(signIn, c.name, onContinue),
    ],
  );
}

/// The ⋯ of [c]'s row beside what every provider's has.
List<MenuEntry> chatGptMenu(
  BuildContext context,
  Connection c, {
  required Future<void> Function() onSignOut,
}) => [
  MenuEntry(
    'Manage usage',
    icon: Icons.open_in_new,
    onPick: () => _manageUsage(context, c),
    running: '', // the browser shows it
  ),
  if (c.chatGpt.signedIn)
    MenuEntry(
      'Sign out',
      icon: Icons.logout,
      onPick: onSignOut,
      running: 'Signing out of ChatGPT…',
    ),
];

Future<void> _manageUsage(BuildContext context, Connection c) =>
    openLinkOrSay(context, Uri.parse(c.chatGpt.usagePage));

/// Says once, after the first sign-in for [c], what its chats are paid with.
Future<void> sayOnPlan(BuildContext context, Connection c) => showDialog(
  context: context,
  builder: (context) => nushiDialog(
    "You're using your ChatGPT plan",
    const Text(
      "Deshi's chats on its models count toward your plan's limits. Under "
      'Manage usage you can see how much, and set a limit for Deshi.',
    ),
    [
      Button(label: 'Manage usage', onPressed: () => _manageUsage(context, c)),
      Button(
        label: 'Got it',
        kind: ButtonKind.primary,
        autofocus: true,
        onPressed: () => Navigator.pop(context),
      ),
    ],
  ),
);

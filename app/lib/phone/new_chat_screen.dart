import 'dart:async';

import 'package:nushi/agents/agent_mark.dart';
import 'package:nushi/agents/agents.dart';
import 'package:nushi/agents/trust_card.dart';
import 'package:nushi/controls/folder_button.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/phone/chats_screen.dart';
import 'package:nushi/phone/groups.dart';
import 'package:nushi/phone/history.dart';
import 'package:nushi/phone/phone.dart';
import 'package:nushi/phone/start_bar.dart';
import 'package:nushi/phone/trust_runs.dart';
import 'package:nushi/phone/ui.dart';
import 'package:nushi/theme/theme.dart';

/// Opens the New chat screen, on [folder] if given ('' for none); a chat
/// started there opens.
Future<void> newPhoneChat(
  BuildContext context,
  Phone phone, {
  String? folder,
}) => Navigator.of(context).push(
  MaterialPageRoute<void>(builder: (_) => NewChatScreen(phone, folder: folder)),
);

/// A new chat: an agent, and a folder (one of the chats', none, or a path
/// typed). It opens on the last of each, so the common one is a tap on
/// [StartBar], which stays under the lists and says what it would start.
///
/// A screen and not a sheet: the browser's back goes by the screens
/// ([PhoneHistory]), and the keyboard and the trust question are over it.
class NewChatScreen extends StatefulWidget {
  const new(this.phone, {super.key, this.folder});

  final Phone phone;

  /// The folder picked at first; the most recent one when null.
  final String? folder;

  @override
  State<NewChatScreen> createState() => _NewChatScreenState();
}

class _NewChatScreenState extends State<NewChatScreen> {
  late final Daemon _daemon = widget.phone.daemon!;
  // The folder asked for first, even when no live chat has it.
  late final List<String> _recent = {
    if (widget.folder case final f? when f.isNotEmpty) f,
    ...recentFolders(_daemon.chats.values),
  }.where((f) => !_daemon.isAssistantHome(f)).toList();
  late String _folder = widget.folder ?? _recent.firstOrNull ?? '';
  String? _picked; // the agent tapped

  /// The agent a chat starts with: the one tapped while it's offered, else
  /// the default among those offered ('' for none).
  String get _agent => switch (_offered(knownAgents)) {
    final offered when offered.contains(_picked) => _picked!,
    final offered => defaultAgent(_daemon, offered),
  };

  /// The agents offered: those installed on the computer, as the Mac's New
  /// chat dialog offers them (ADR 0037).
  static List<String> _offered(Map<String, Agent> agents) => [
    for (final a in agents.values)
      if (installed(a)) a.name,
  ];
  final _typed = TextEditingController();
  bool _starting = false;
  bool _all = false; // every recent folder shows, as asked

  /// How many of them show at first; one more shows with them, as saying
  /// there's one more takes as much.
  int get _few => _recent.length == 6 ? 6 : 5;
  TrustAsk? _asked; // the trust question shown, until answered

  @override
  void initState() {
    super.initState();
    listAgents(_daemon.client).ignore(); // as they are now, as on the Mac
    _daemon.addListener(_trust);
  }

  @override
  void dispose() {
    _daemon.removeListener(_trust);
    // Backing out is a no: the start doesn't wait on a question gone.
    _asked?.decide(start: false);
    _daemon.trustAsk?.decide(start: false);
    _typed.dispose();
    super.dispose();
  }

  /// A folder that brings code of its own asks first, as on the Mac, with
  /// each thing it runs, exactly: "Start anyway" approves them, or "Start
  /// with them" for an agent that can start without ([TrustAsk.holdsBack]).
  void _trust() {
    final ask = _daemon.trustAsk;
    if (ask == null || !mounted) return;
    _daemon.trustAsk = null;
    _asked = ask;
    unawaited(
      showDialog<({bool without})>(
        context: context,
        builder: (context) => nushiDialog(
          'Start ${agentTitle(ask.agent)} here?',
          TrustRuns(ask),
          [
            Button(label: 'Cancel', onPressed: () => Navigator.pop(context)),
            if (ask.canLeaveOut)
              Button(
                label: ask.goOnWithout,
                onPressed: () => Navigator.pop(context, (without: true)),
              ),
            Button(
              label: ask.goOn,
              kind: ButtonKind.primary,
              onPressed: () => Navigator.pop(context, (without: false)),
            ),
          ],
        ),
      ).then(
        (go) => ask.decide(start: go != null, without: go?.without ?? false),
      ),
    );
  }

  /// The folder a chat starts in: the one typed, else the one picked.
  String get _chosen {
    final typed = _typed.text.trim();
    return typed.isEmpty ? _folder : typed;
  }

  Future<void> _start() async {
    if (_starting) return; // a second tap, before the first one shows
    final agent = _agent;
    setState(() {
      _starting = true;
      // Kept, so that after a failure Start tries the same again.
      _picked = agent;
    });
    try {
      final id = await _daemon.startChat(_chosen, agent);
      final chat = _daemon.chats[id];
      if (!mounted) return;
      if (chat != null) {
        Navigator.of(context).pop();
        await openPhoneChat(context, widget.phone, chat);
      }
    } on Object catch (e) {
      if (mounted) {
        showFailure(Toasts.maybeOf(context), errorText(e), replace: true);
      }
    } finally {
      if (mounted) setState(() => _starting = false);
    }
  }

  @override
  Widget build(BuildContext context) => ValueListenableBuilder(
    valueListenable: agentList,
    builder: (context, agents, _) => PhoneScreen(
      title: 'New chat',
      // Whole, not a lazy list: a field typed in and what's picked are
      // there to scroll back to.
      body: SingleChildScrollView(
        padding: const EdgeInsets.only(bottom: 16),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [_agents(agents), _folders()],
        ),
      ),
      bottom: (_) => StartBar(
        agent: _agent,
        folder: _chosen,
        starting: _starting,
        onStart: _start,
      ),
    ),
  );

  Widget _agents(Map<String, Agent> agents) {
    final offered = [
      for (final a in agents.values)
        if (installed(a)) a,
    ];
    return PhoneGroup(
      title: 'Agent',
      rows: [
        if (offered.isEmpty && agents.isNotEmpty)
          Padding(
            padding: const EdgeInsets.all(16),
            child: Text(
              'No agent is installed on your computer.',
              style: phoneText(
                context,
                color: NushiTheme.of(context).t.textSecondary,
              ),
            ),
          ),
        for (final a in offered)
          PhoneChoice(
            a.title,
            // Why it isn't ready, or why it didn't start before.
            detail: a.ready ? _daemon.cantStart[a.name] ?? '' : a.problem,
            mark: AgentMark(a.name),
            picked: _agent == a.name,
            onTap: _starting ? null : () => setState(() => _picked = a.name),
          ),
      ],
    );
  }

  Widget _folders() {
    final t = NushiTheme.of(context).t;
    final typed = _typed.text.trim().isNotEmpty;
    Widget icon(IconData icon) => Icon(icon, size: 20, color: t.textSecondary);
    Widget folder(String f) {
      final (name, parent) = folderParts(f, scratch: f.isEmpty);
      return PhoneChoice(
        name,
        detail: parent,
        mark: icon(
          f.isEmpty ? Icons.folder_off_outlined : Icons.folder_outlined,
        ),
        picked: !typed && _folder == f,
        onTap: _starting
            ? null
            : () {
                FocusScope.of(context).unfocus(); // picked: no more typing
                setState(() {
                  _folder = f;
                  _typed.clear();
                });
              },
      );
    }

    final shown = _all ? _recent : _recent.take(_few).toList();
    final more = _recent.length - shown.length;
    return PhoneGroup(
      title: 'Folder',
      rows: [
        for (final f in shown) folder(f),
        if (more > 0)
          PhoneRow(
            onTap: () => setState(() => _all = true),
            minHeight: touch + 4,
            child: Padding(
              padding: const EdgeInsets.only(
                left: PhoneChoice.markWide + PhoneChoice.markGap,
              ),
              child: Text(
                '$more more folders',
                style: phoneText(context, color: t.accentInk),
              ),
            ),
          ),
        folder(''),
        Padding(
          padding: const EdgeInsets.fromLTRB(16, 8, 16, 10),
          child: TextField(
            controller: _typed,
            onChanged: (_) => setState(() {}),
            readOnly: _starting,
            autocorrect: false,
            enableSuggestions: false,
            // Its label too, clear of the bar under it.
            scrollPadding: const EdgeInsets.all(16),
            style: phoneText(context),
            decoration: const InputDecoration(
              hintText: 'Another folder: /Users/you/project',
              hintMaxLines: 1,
            ),
          ),
        ),
      ],
    );
  }
}

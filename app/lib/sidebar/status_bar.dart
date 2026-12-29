import 'dart:async';
import 'dart:io';

import 'package:connectrpc/connect.dart';
import 'package:fixnum/fixnum.dart';
import 'package:nushi/agents/agent_mark.dart';
import 'package:nushi/chats/chat.dart';
import 'package:nushi/chats/chat_menu.dart';
import 'package:nushi/controls/menu.dart' show Menu;
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/app_install.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/daemon/restart_daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/native/native.dart';
import 'package:nushi/settings/history_table.dart' show diskSize;
import 'package:nushi/settings/remote.dart';
import 'package:nushi/sidebar/status_spend.dart';
import 'package:nushi/theme/theme.dart';

/// How often the memory is read while the window shows: a few
/// milliseconds of the daemon's time.
const _every = Duration(seconds: 5);

/// Today's spend ([TodaySpend]) and the memory Nushi takes (agents,
/// daemon, app), which opens a list of the awake chats, each with Sleep:
/// the card at the sidebar's foot (ADR 0111; a bar along the
/// window's bottom until then). It hides with the sidebar: a line under
/// the main pane in its place changed the pane's height each time the
/// sidebar came or went.
class StatusBar extends StatefulWidget {
  const new(this.daemon, {super.key});

  final Daemon daemon;

  /// The card's height.
  static const cardHeight = 34.0;

  @override
  State<StatusBar> createState() => _StatusBarState();
}

class _StatusBarState extends State<StatusBar> {
  late final Timer _timer;
  late final AppLifecycleListener _lifecycle;

  /// The daemon's last reading: the card goes and comes with the sidebar,
  /// and one that comes shows what the last read rather than nothing.
  static final _last = Expando<GetMemoryResponse>();
  late GetMemoryResponse? _memory = _last[widget.daemon];

  late final _spend = TodaySpend(widget.daemon);

  @override
  void initState() {
    super.initState();
    _timer = Timer.periodic(_every, (_) {
      if (widget.daemon.macView.window) unawaited(_read());
    });
    // The window back from hidden reads at once: the last reading may be
    // hours old.
    _lifecycle = AppLifecycleListener(onShow: () => unawaited(_read()));
    unawaited(_read());
  }

  @override
  void dispose() {
    _timer.cancel();
    _lifecycle.dispose();
    _spend.dispose();
    super.dispose();
  }

  /// Whether the daemon said it can't read memory: then nothing asks
  /// again, the window shown or not.
  bool _unread = false;

  Future<void> _read() async {
    if (_unread || !widget.daemon.connected) return;
    try {
      final m = await widget.daemon.client.getMemory(
        GetMemoryRequest(appPid: pid),
      );
      // A reading that shows as the last did draws nothing: a frame
      // draws the whole window.
      if (!mounted || _memory != null && _shows(m) == _shows(_memory!)) {
        return;
      }
      _last[widget.daemon] = m;
      setState(() => _memory = m);
    } on ConnectException catch (e) {
      // The daemon's OS doesn't say (Windows, so far): asking again
      // won't change that, so the card shows no memory. Any other
      // failure keeps the last reading until the next one.
      if (e.code == Code.unimplemented) {
        _timer.cancel();
        _unread = true;
      }
    } on Object {
      // The last reading stays until the next one.
    }
  }

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final small = theme
        .ui(t.textMuted, size: 12)
        .copyWith(fontFeatures: const [FontFeature.tabularFigures()]);
    return Container(
      height: StatusBar.cardHeight,
      padding: const EdgeInsets.symmetric(horizontal: 6),
      decoration: cardBox(t, radius: NushiTheme.control),
      // Two quiet figures, each with what says what it is: today's spend
      // at the start, the memory at the end, the remote's mark before it.
      // Without a spend the start is empty: the memory and the mark stay
      // where they are, so nothing moves as a spend comes or goes. A
      // narrow card scales the spend down rather than cutting it.
      child: ValueListenableBuilder(
        valueListenable: _spend,
        builder: (context, spent, _) {
          // Its list names the chats and offers Sleep as each one's look
          // says: it follows the daemon's list and each chat's look.
          final memory = switch (_memory) {
            final m? => ListenableBuilder(
              listenable: widget.daemon,
              builder: (context, _) => ListenableBuilder(
                listenable: Listenable.merge([
                  for (final c in widget.daemon.chats.values) c.look,
                ]),
                builder: (context, _) => _MemoryButton(
                  m,
                  widget.daemon,
                  onOpen: _read,
                  style: small,
                ),
              ),
            ),
            null => null,
          };
          return Row(
            children: [
              Expanded(
                child: switch (spent) {
                  final s? => Align(
                    alignment: Alignment.centerLeft,
                    child: FittedBox(
                      fit: BoxFit.scaleDown,
                      child: SpendButton(s, widget.daemon, style: small),
                    ),
                  ),
                  null => const SizedBox.shrink(),
                },
              ),
              const RemoteMark(),
              ?memory,
            ],
          );
        },
      ),
    );
  }
}

/// The process total. The in-process transcripts are already in the daemon.
int _total(GetMemoryResponse m) =>
    m.chats.values.fold(0, (a, n) => a + n.toInt()) +
    (m.daemon + m.app + m.other).toInt();

/// What [m] shows, in the bar and its menu, as the menu rounds it.
String _shows(GetMemoryResponse m) => [
  bytes(_total(m)),
  for (final id in m.chats.keys.toList()..sort())
    '$id ${bytes(m.chats[id]!.toInt())}',
  for (final id in m.transcripts.keys.toList()..sort())
    'transcript $id ${diskSize(m.transcripts[id]!.toInt())}',
  for (final n in [m.daemon, m.app, m.other]) bytes(n.toInt()),
].join(', ');

/// "1.2 GB", "240 MB", or less than a megabyte for a small command.
String bytes(int n) => switch (n) {
  < 1 << 20 => diskSize(n),
  < 1000 << 20 => '${(n / (1 << 20)).round()} MB',
  _ => '${(n / (1 << 30)).toStringAsFixed(1)} GB',
};

/// Every label the memory menu's buttons can show at rest, and the one
/// shown after a spinner while the daemon restarts: each button keeps
/// room for all of them.
const _actions = ['Sleep', 'Restart'];
const _restarting = 'Restarting…';

/// A row of the memory menu, a menu row's height (`docs/design.md`).
const _rowHeight = 30.0;

/// The total, and on a click what makes it up; [onOpen] reads it again.
class _MemoryButton extends StatelessWidget {
  const new(this.m, this.daemon, {required this.onOpen, required this.style});

  final GetMemoryResponse m;
  final Daemon daemon;
  final VoidCallback onOpen;
  final TextStyle style;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final total = _total(m);
    // A sleep can reach the app before the next memory reading.
    List<(ChatState, int)> awake(Map<String, Int64> sizes) => [
      for (final e in sizes.entries)
        if (daemon.chats[e.key] case final c? when !c.asleep && !c.archived)
          (c, e.value.toInt()),
    ]..sort((a, b) => b.$2.compareTo(a.$2));
    // A built-in agent's command processes go under its transcript.
    final chats = awake(m.chats)
      ..removeWhere((e) => m.transcripts.containsKey(e.$1.id));
    final transcripts = awake(m.transcripts);
    final asleep = daemon.chats.values
        .where((c) => c.asleep && !c.archived)
        .length;
    // Every row is a menu row's height, its action a compact button in
    // one column, each as wide as the widest label the menu can show, so
    // Sleep and Restart match and Restarting… keeps Restart's place. When
    // any row has one, a row without keeps the column empty, so the
    // numbers line up; when none has, the numbers end at the menu's edge.
    final restarts = native.install.restartsDaemon;
    final anyAction =
        restarts || chats.followedBy(transcripts).any((e) => e.$1.canSleep);
    Widget button(
      String label,
      VoidCallback? onPressed, {
      bool running = false,
    }) => Button(
      label: label,
      roomFor: _actions,
      runningLabel: _restarting,
      running: running,
      onPressed: onPressed,
    );
    Widget row(Widget name, String amount, {ChatState? chat, Widget? action}) {
      final act =
          action ??
          (chat != null && chat.canSleep
              ? button(
                  'Sleep',
                  () => sleepChat(context, chat, daemon).then((_) => onOpen()),
                )
              : null);
      return Padding(
        padding: const EdgeInsets.fromLTRB(10, 0, 6, 0),
        child: SizedBox(
          width: 340,
          height: _rowHeight,
          child: Row(
            children: [
              if (chat != null) ...[
                AgentMark(chat.agent, size: 12),
                const SizedBox(width: 6),
              ],
              Expanded(child: name),
              const SizedBox(width: 8),
              Text(amount, style: theme.ui(t.textSecondary, size: 12)),
              if (act != null || anyAction) const SizedBox(width: 12),
              if (act != null)
                act
              else if (anyAction)
                Visibility(
                  visible: false,
                  maintainState: true,
                  maintainAnimation: true,
                  maintainSize: true,
                  child: button('', null),
                ),
            ],
          ),
        ),
      );
    }

    Widget label(String text, [String detail = '']) => Text.rich(
      TextSpan(
        children: [
          TextSpan(text: text, style: theme.ui(t.text, size: 12)),
          if (detail.isNotEmpty)
            TextSpan(text: '  $detail', style: theme.ui(t.textMuted, size: 12)),
        ],
      ),
      maxLines: 1,
      overflow: TextOverflow.ellipsis,
    );
    Widget caption(String text) => Padding(
      padding: const EdgeInsets.fromLTRB(10, 3, 10, 3),
      child: Text(text, style: theme.ui(t.textMuted, size: 12)),
    );
    return MenuAnchor(
      alignmentOffset: const Offset(0, Menu.gap),
      menuChildren: [
        for (final w in <Widget>[
          for (final (c, n) in chats)
            row(label(c.shownTitle), bytes(n), chat: c),
          if (transcripts.isNotEmpty) ...[
            tooltip(
              context,
              'These chats share the daemon process. The size beside each '
              'chat covers its transcript in memory, including side chats. '
              'Commands run in separate processes.',
              caption('Transcripts included in Nushi daemon'),
            ),
            for (final (c, n) in transcripts) ...[
              row(label(c.shownTitle), diskSize(n), chat: c),
              if (m.chats[c.id] case final size? when size > 0)
                row(
                  Padding(
                    padding: const EdgeInsets.only(left: 18),
                    child: label('Command processes'),
                  ),
                  bytes(size.toInt()),
                ),
            ],
          ],
          if (chats.isNotEmpty || transcripts.isNotEmpty)
            const Divider(height: 9),
          // Apart: one large number for both read as the daemon's.
          if (m.app > 0) row(label('Nushi app'), bytes(m.app.toInt())),
          row(
            label('Nushi daemon'),
            bytes(m.daemon.toInt()),
            action: restarts
                ? button(
                    'Restart',
                    daemon.restarting
                        ? null
                        : () => restartDaemonAsking(context, daemon),
                    running: daemon.restarting,
                  )
                : null,
          ),
          if (m.other > 0)
            row(label('Terminals and other'), bytes(m.other.toInt())),
          if (asleep > 0) caption('$asleep asleep'),
        ])
          // A menu's row: compact (ADR 0122).
          ControlScale.compact(child: w),
      ],
      builder: (context, menu, _) => Tap(
        onTap: () {
          if (menu.isOpen) return menu.close();
          onOpen();
          menu.open();
        },
        tooltip: 'The memory Nushi takes',
        padding: const EdgeInsets.symmetric(horizontal: 6, vertical: 3),
        child: Row(
          spacing: 4,
          children: [
            Icon(Icons.memory, size: 12, color: t.textMuted),
            Text(bytes(total), style: style),
          ],
        ),
      ),
    );
  }
}

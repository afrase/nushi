import 'dart:async' show FutureOr;
import 'dart:math' show min;

import 'package:nushi/chats/chat.dart';
import 'package:nushi/composer/replies.dart';
import 'package:nushi/composer/run_text.dart';
import 'package:nushi/composer/settled.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/motion/motion.dart';
import 'package:nushi/theme/theme.dart';
import 'package:nushi/transcript/from_chat_label.dart';
import 'package:nushi/transcript/stop_label.dart';

/// The messages waiting for the agent, as pills over the composer: a click
/// takes one back to edit ([onEdit]), ⏩ sends it now, in place of the
/// running turn ([onSendNow]; a turn runs), × drops it ([onRemove]). One
/// another chat's agent sent (ADR 0170) leads with that chat's pill and
/// isn't the user's to edit: no click takes it back, ⏩ and × as ever.
/// On the phone each is a row as wide as the box, "Send now" in words
/// where they fit, and past a few the rows scroll, so the transcript
/// keeps its room.
///
/// A pill coming pops in ([Enter.pop], from 0.96); one going (sent, edited or
/// removed) fades out rising over [Motion.exit], where it was, taking no
/// click. With Reduce Motion they come and go at once.
class QueuePills extends StatefulWidget {
  const new(
    this.chat, {
    required this.daemon,
    required this.onEdit,
    required this.onRemove,
    this.onSendNow,
    super.key,
  });

  final ChatState chat;
  final Daemon daemon;
  final FutureOr<void> Function(QueuedMessage) onEdit;
  final FutureOr<void> Function(QueuedMessage) onRemove;
  final FutureOr<void> Function(QueuedMessage)? onSendNow;

  @override
  State<QueuePills> createState() => _QueuePillsState();
}

class _QueuePillsState extends State<QueuePills> {
  List<QueuedMessage> _shown = []; // the queue as last built, going ones too
  final _going = <String>{}; // ids fading out
  Set<String>? _first; // the ids it was first built with: no pop

  /// The queue, with the pills going kept where they were.
  List<QueuedMessage> _merged(List<QueuedMessage> queue) {
    final ids = {for (final m in queue) m.id};
    final still = reduceMotion(context);
    final out = [...queue];
    for (final (i, m) in _shown.indexed) {
      if (ids.contains(m.id)) {
        _going.remove(m.id); // back again
        continue;
      }
      if (still) continue;
      _going.add(m.id);
      out.insert(i.clamp(0, out.length), m);
    }
    return _shown = out;
  }

  void _gone(String id) {
    if (!mounted || !_going.remove(id)) return;
    setState(() => _shown = [..._shown.where((m) => m.id != id)]);
  }

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final chat = widget.chat;
    final first = _first ??= {for (final m in chat.queue) m.id};
    final touch = TouchTargets.of(context);
    final pills = [
      for (final m in _merged(chat.queue))
        _PillMotion(
          key: ValueKey(m.id),
          play: !first.contains(m.id),
          going: _going.contains(m.id),
          onGone: () => _gone(m.id),
          child: _pill(theme, t, m, touch: touch),
        ),
    ];
    return Padding(
      padding: const EdgeInsets.only(bottom: 6),
      child: touch
          ? ConstrainedBox(
              constraints: const BoxConstraints(maxHeight: _rowsHigh),
              child: SingleChildScrollView(
                primary: false,
                // One that goes leaves its buttons' place to another's.
                child: Settled(
                  what: [
                    chat.started != null,
                    for (final m in _shown) m.id,
                  ].join(' '),
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.stretch,
                    spacing: 6,
                    children: pills,
                  ),
                ),
              ),
            )
          : Wrap(spacing: 6, runSpacing: 6, children: pills),
    );
  }

  /// The most a phone's rows take: two, and part of the next, which says
  /// there are more.
  static const double _rowsHigh = 2.5 * (TouchTargets.size + 6);

  /// The narrowest row, for text at its own size, with "Send now" in words.
  static const _wordsFrom = 280.0;

  Widget _pill(
    NushiTheme theme,
    Tokens t,
    QueuedMessage m, {
    required bool touch,
  }) {
    final chat = widget.chat;
    final onEdit = widget.onEdit;
    final onRemove = widget.onRemove;
    final onSendNow = widget.onSendNow;
    return Container(
      // One from another chat has its pill's room too.
      constraints: touch
          ? null
          : BoxConstraints(maxWidth: m.hasFromChat() ? 400 : 300),
      // Clipped to its round ends, as an icon button's tint at one isn't.
      clipBehavior: Clip.antiAlias,
      decoration: cardBox(t, radius: touch ? NushiTheme.card : NushiTheme.pill),
      child: LayoutBuilder(
        builder: (context, box) => Row(
          mainAxisSize: touch ? MainAxisSize.max : MainAxisSize.min,
          children: [
            if (m.hasFromChat())
              Flexible(
                fit: touch ? FlexFit.tight : FlexFit.loose,
                child: _fromChat(theme, t, m, widget.daemon),
              )
            else
              Flexible(
                fit: touch ? FlexFit.tight : FlexFit.loose,
                child: Tap(
                  onTap: () => onEdit(m),
                  tooltip: 'Edit',
                  radius: touch ? NushiTheme.card : NushiTheme.pill,
                  padding: const EdgeInsets.fromLTRB(12, 5, 4, 5),
                  child: Row(
                    mainAxisSize: MainAxisSize.min,
                    spacing: 6,
                    children: [
                      Icon(Icons.schedule, size: 13, color: t.textMuted),
                      Flexible(
                        child: m.toSubagentStop
                            ? Text.rich(
                                stopLabel(
                                  theme,
                                  t.textSecondary,
                                  chat,
                                  name: m.toSubagentName,
                                  call: m.toSubagent,
                                ),
                                maxLines: 1,
                                overflow: TextOverflow.ellipsis,
                              )
                            : Text(
                                _label(m),
                                maxLines: 1,
                                overflow: TextOverflow.ellipsis,
                                style: theme.ui(t.textSecondary, size: 12),
                              ),
                      ),
                    ],
                  ),
                ),
              ),
            if (onSendNow case final now?
                when chat.started != null && !m.toSubagentStop)
              if (touch &&
                  box.maxWidth >=
                      MediaQuery.textScalerOf(context).scale(_wordsFrom))
                Padding(
                  key: const ValueKey('now'),
                  padding: const EdgeInsets.symmetric(horizontal: 8),
                  child: LinkText(
                    'Send now',
                    tooltip: 'Send now: stop the turn and send it',
                    onTap: () => now(m),
                  ),
                )
              else
                IconTap(
                  Icons.fast_forward,
                  key: const ValueKey('now'),
                  size: 13,
                  tooltip: 'Send now: stop the turn and send it',
                  onTap: () => now(m),
                ),
            // Keyed, both: a press held on one is never the other's as Send
            // now comes or goes.
            IconTap(
              Icons.close,
              key: const ValueKey('remove'),
              size: 13,
              tooltip: 'Remove',
              onTap: () => onRemove(m),
            ),
          ],
        ),
      ),
    );
  }
}

/// A queued message from another chat (ADR 0170): its pill, the sender's
/// title, then its text in a line (an ended turn's has none: how it
/// ended); no edit. The text's tooltip (a long press on the phone) is
/// the message whole, to read before Send now or Remove.
Widget _fromChat(NushiTheme theme, Tokens t, QueuedMessage m, Daemon daemon) =>
    Padding(
      padding: const EdgeInsets.fromLTRB(3, 3, 4, 3),
      child: LayoutBuilder(
        builder: (context, box) {
          final line = Text(
            m.fromChat.ended.isNotEmpty
                ? (m.fromChat.ended == 'failed' ? 'failed' : 'finished')
                : _label(m),
            maxLines: 1,
            overflow: TextOverflow.ellipsis,
            style: theme.ui(t.textSecondary, size: 12),
          );
          return Row(
            mainAxisSize: MainAxisSize.min,
            spacing: 6,
            children: [
              // The pill's whole up to a point, and never more than 60% of
              // the room: the text gives way first, but some of it shows.
              ConstrainedBox(
                constraints: BoxConstraints(
                  maxWidth: min(180, box.maxWidth * 0.6),
                ),
                child: FromChatPill(m.fromChat, daemon, compact: true),
              ),
              Flexible(
                child: m.text.trim().isEmpty
                    ? line
                    : tooltip(context, _whole(m.text), line),
              ),
            ],
          );
        },
      ),
    );

/// The most of a queued message its tooltip shows.
const _wholeMax = 1200;

/// A queued message's text as its tooltip shows it: whole, unless it is
/// longer than [_wholeMax], then its start.
String _whole(String text) {
  final s = text.trim();
  return s.length <= _wholeMax ? s : '${s.substring(0, _wholeMax)}…';
}

/// A pill popping in, unless not [play]; [going], fading out rising over
/// [Motion.exit], then [onGone].
class _PillMotion extends StatefulWidget {
  const new({
    required this.play,
    required this.going,
    required this.onGone,
    required this.child,
    super.key,
  });

  final bool play;
  final bool going;
  final VoidCallback onGone;
  final Widget child;

  @override
  State<_PillMotion> createState() => _PillMotionState();
}

class _PillMotionState extends State<_PillMotion>
    with SingleTickerProviderStateMixin {
  late final _out = AnimationController(vsync: this, duration: Motion.exit)
    ..addStatusListener((s) {
      if (s.isCompleted) widget.onGone();
    });

  @override
  void initState() {
    super.initState();
    if (widget.going) _out.forward().ignore();
  }

  @override
  void didUpdateWidget(_PillMotion old) {
    super.didUpdateWidget(old);
    if (widget.going == old.going) return;
    widget.going ? _out.forward().ignore() : _out.value = 0;
  }

  @override
  void dispose() {
    _out.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) => IgnorePointer(
    ignoring: widget.going,
    child: ExcludeFocus(
      excluding: widget.going,
      child: AnimatedBuilder(
        animation: _out,
        builder: (context, child) {
          final v = Motion.leave.transform(_out.value);
          return Opacity(
            opacity: 1 - v,
            child: Transform.translate(offset: Offset(0, -6 * v), child: child),
          );
        },
        child: Enter.pop(play: widget.play, from: 0.96, child: widget.child),
      ),
    ),
  );
}

/// A queued message in one line: its text, or what it holds.
String _label(QueuedMessage m) {
  final (body, commands) = splitCommands(m.text);
  final (replies, text) = splitReplies(body);
  final line = (text.isEmpty ? replies.firstOrNull?.text ?? '' : text)
      .replaceAll(RegExp(r'\s+'), ' ')
      .trim();
  if (line.isNotEmpty) {
    return m.toSubagentName.isEmpty ? line : 'To ${m.toSubagentName}: $line';
  }
  if (replies.isNotEmpty) return 'Reply';
  if (commands.firstOrNull case final c?) return '! ${c.command}';
  return m.images.length == 1 ? 'An image' : '${m.images.length} images';
}

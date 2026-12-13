import 'package:nushi/chats/chat.dart';
import 'package:nushi/controls/controls.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/text/plain_text.dart';
import 'package:nushi/theme/theme.dart';

/// The most lines an offer's button grows to: words that need more show
/// as plain text in its place, never as a cut button.
const offerLines = 3;

/// The most offers drawn under one reply (spec 9.1): Nushi's instructions
/// ask for up to three, and more are left out of the text but not drawn.
const maxOffers = 3;

/// One offer line, whole: `<offer>text</offer>`, its text not empty and
/// holding no other tag of its kind.
final _offerLine = RegExp(r'^<offer>(.*)</offer>$');

/// An assistant's reply split for drawing (ADR 0168, spec 9.1): its text,
/// what shows as Markdown, and its offers, the buttons under it, in order.
typedef SplitReply = ({String text, List<String> offers});

/// [line]'s offer, trimmed, or null when it isn't a whole offer line.
String? _offerOf(String line) {
  final m = _offerLine.firstMatch(line.trim());
  if (m == null) return null;
  final text = m.group(1)!.trim();
  if (text.isEmpty || text.contains('<offer>') || text.contains('</offer>')) {
    return null;
  }
  return text;
}

/// Joiners: ZWNJ (U+200C) and ZWJ (U+200D), which ordinary words (a
/// Persian half-space, Indic scripts) and emoji sequences hold.
final _joiners = RegExp('[\u200C\u200D]');

/// Whether [offer] holds no control, bidirectional or invisible
/// character ([plainName] would leave it as it is), joiners aside: they
/// join what's drawn and hide nothing.
bool _plain(String offer) {
  final bare = offer.replaceAll(_joiners, '');
  return plainName(bare) == bare;
}

/// Whether [line] is an offer line still arriving: `<offer>` begun and not
/// closed, or a start of it ("<of").
bool _arriving(String line) {
  final l = line.trim();
  if (l.isEmpty) return false;
  if (l.startsWith('<offer>')) return !l.endsWith('</offer>');
  return '<offer>'.startsWith(l);
}

/// The assistant's reply [text] split into what shows and its offers: the
/// trailing lines that are each, trimmed, `<offer>text</offer>` (blank
/// lines between them too) leave the text; the first [maxOffers] of them
/// are its offers, their text as written. An offer mid-message, one in
/// other words on its line or one escaped (`\<offer>`) stays text. One
/// whose text starts with "/" leaves the text but isn't drawn: pressed, it
/// would run as the agent's command (Claude's /compact), not go as the
/// user's message. Nor is one holding a control, bidirectional or
/// invisible character ([plainName] would change it), joiners aside: its
/// button could show other words than it sends. While
/// [live], a last line that is an offer on its way is left out too, so it
/// never flashes as text.
SplitReply splitOffers(String text, {bool live = false}) {
  final lines = text.split('\n');
  var end = lines.length;
  bool blank(int i) => lines[i].trim().isEmpty;
  while (end > 0 && blank(end - 1)) {
    end--;
  }
  final whole = end;
  if (live && end > 0 && _arriving(lines[end - 1])) end--;
  final found = <String>[];
  var start = end;
  for (var i = end - 1; i >= 0; i--) {
    if (blank(i)) continue;
    final offer = _offerOf(lines[i]);
    if (offer == null) break;
    found.add(offer);
    start = i;
  }
  if (found.isEmpty && end == whole) return (text: text, offers: const []);
  return (
    text: lines.take(start).join('\n').trimRight(),
    offers: found.reversed
        .where((o) => !o.startsWith('/') && _plain(o))
        .take(maxOffers)
        .toList(),
  );
}

/// Whether [offer] was sent as the user's message after [item] in
/// [chat] (spec 9.2: pressed is derived, so it holds after a relaunch and
/// on the phone): a later user message of the same text, or one this app
/// is sending or has queued.
bool offerSent(ChatState chat, Item item, String offer) {
  bool same(String text) => text.trim() == offer;
  final at = chat.items.indexWhere((it) => it.id == item.id);
  if (at >= 0) {
    for (final it in chat.items.skip(at + 1)) {
      if (it.kind == ItemKind.ITEM_KIND_USER_MESSAGE &&
          it.scheduled.isEmpty &&
          same(it.text)) {
        return true;
      }
    }
  }
  return chat.outbox.sending.any((it) => same(it.text)) ||
      chat.queue.any((m) => same(m.text));
}

/// Sends [text] to [chat] as the user's message, as the composer sends
/// what's typed: at once to an idle chat, shown faint until its echo;
/// queued after the turn to a busy one.
Future<void> sendAsTyped(Daemon daemon, ChatState chat, String text) async {
  final busy = chat.busy;
  final shown = !busy && !chat.asleep ? chat.outbox.send(text, []) : null;
  try {
    final r = await daemon.sendPrompt(
      SendPromptRequest(chatId: chat.id, text: text, queue: busy),
    );
    if (shown != null) {
      r.ranCommand ? chat.outbox.ran(shown) : chat.outbox.sent(shown);
    }
  } on Object {
    if (shown != null) chat.outbox.unsend(shown, fade: Duration.zero);
    rethrow;
  }
}

/// The offers under an assistant's reply [item] (ADR 0168, spec 9.1 and
/// 9.2): a wrapping row of pills, each holding its offer's words whole,
/// wrapped to at most [offerLines] lines; words that need more are plain
/// text in their place, with no button, never a cut one. A press
/// sends them as the user's message and the pill fills with a check at
/// once; pressed (a later message of its words) it takes no press again,
/// and the others stay pressable. None while the assistant's offers are
/// off (2.12), on the Mac and the phone.
class OfferRow extends StatefulWidget {
  const new({
    required this.offers,
    required this.item,
    required this.chat,
    required this.daemon,
    super.key,
  });

  final List<String> offers;
  final Item item;
  final ChatState chat;
  final Daemon daemon;

  @override
  State<OfferRow> createState() => _OfferRowState();
}

class _OfferRowState extends State<OfferRow> {
  /// Offers pressed here whose message the chat doesn't show yet: once it
  /// does (sent, sending or queued), the chat alone says pressed, so a
  /// queued message taken out frees its pill.
  final _pressed = <String>{};

  /// Whether [offer] shows pressed.
  bool _done(String offer) {
    if (offerSent(widget.chat, widget.item, offer)) {
      _pressed.remove(offer); // the chat says so from here
      return true;
    }
    return _pressed.contains(offer);
  }

  Future<void> _send(String offer) async {
    setState(() => _pressed.add(offer));
    try {
      await sendAsTyped(widget.daemon, widget.chat, offer);
    } on Object {
      if (mounted) setState(() => _pressed.remove(offer));
      rethrow;
    }
  }

  @override
  Widget build(BuildContext context) => ListenableBuilder(
    listenable: Listenable.merge([widget.chat, widget.daemon.assistant]),
    builder: (context, _) {
      if (widget.daemon.assistant.value?.offersOff ?? false) {
        return const SizedBox.shrink();
      }
      final theme = NushiTheme.of(context);
      return Padding(
        padding: const EdgeInsets.only(top: 8),
        child: LayoutBuilder(
          builder: (context, box) => Wrap(
            spacing: 8,
            runSpacing: 8,
            children: [
              for (final offer in widget.offers)
                // Read whole before it's sent, on the phone too.
                if (PillButton.fits(
                  context,
                  offer,
                  box.maxWidth,
                  lines: offerLines,
                ))
                  PillButton(
                    key: ValueKey(offer),
                    label: offer,
                    lines: offerLines,
                    done: _done(offer),
                    onPressed: () => _send(offer),
                  )
                else
                  Text(
                    offer,
                    key: ValueKey(offer),
                    style: theme.ui(theme.t.textSecondary, size: 13),
                  ),
            ],
          ),
        ),
      );
    },
  );
}

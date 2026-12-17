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

/// Whether the assistant's [reply] in [chat] shows its offers (ADR 0168,
/// spec 9.2): only while it is the chat's latest reply and nothing was
/// sent after it. A message after it takes them away: one in the chat
/// (the user's, typed or an offer, or a schedule's run), one waiting in
/// its queue, or one this app sends (`answered` of the chat's outbox),
/// from the moment it's sent, shown or not. So they stay gone after a
/// relaunch, a reload and on the phone, and an earlier reply never shows
/// them. A subagent's messages are no reply, and a quiet run's, drawn as
/// nothing, are none either: a reply it follows keeps its offers. A
/// message that leaves the chat unsent (its send failed, taken back from
/// the queue or on Stop) gives them back. A message from another chat
/// (ADR 0170) isn't the user's answer: in the chat or queued, it leaves
/// them, until the assistant's reply to it takes their place.
bool offersShown(ChatState chat, Item reply) {
  final out = chat.outbox;
  if (out.sending.any((s) => !out.unsent.contains(s.id)) ||
      chat.queue.any((m) => !m.hasFromChat())) {
    return false;
  }
  for (final it in chat.items.reversed) {
    if (it.id == out.answered) return false;
    if (it.parent.isNotEmpty || it.quiet || it.hasFromChat()) continue;
    if (it.kind == ItemKind.ITEM_KIND_USER_MESSAGE) return false;
    if (it.kind == ItemKind.ITEM_KIND_AGENT_MESSAGE) return it.id == reply.id;
  }
  return false;
}

/// Sends [text] to [chat] as the user's message, as the composer sends
/// what's typed: at once to an idle chat, shown faint until its echo;
/// queued after the turn to a busy one.
Future<void> sendAsTyped(Daemon daemon, ChatState chat, String text) async {
  final busy = chat.busy;
  final mark = chat.outbox.answer(chat.items.lastOrNull?.id);
  final shown = !busy && !chat.asleep ? chat.outbox.send(text, []) : null;
  try {
    final r = await daemon.sendPrompt(
      SendPromptRequest(chatId: chat.id, text: text, queue: busy),
    );
    if (shown != null) {
      r.ranCommand ? chat.outbox.ran(shown) : chat.outbox.sent(shown);
    }
    if (r.ranCommand) chat.outbox.unanswer(mark); // no message in the chat
  } on Object {
    if (shown != null) chat.outbox.unsend(shown, fade: Duration.zero);
    chat.outbox.unanswer(mark);
    rethrow;
  }
}

/// The offers under an assistant's reply [item] (ADR 0168, spec 9.1 and
/// 9.2): a wrapping row of pills, each holding its offer's words whole,
/// wrapped to at most [offerLines] lines; words that need more are plain
/// text in their place, with no button, never a cut one. A press sends
/// them as the user's message. Only while [offersShown]: a message sent
/// after the reply, pressed or typed, takes the row away at once, and a
/// send that fails brings it back. None while the assistant's offers are
/// off (2.12), on the Mac and the phone. Its own room above it, so a reply
/// without it is laid out as one that never had offers.
class OfferRow extends StatelessWidget {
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
  Widget build(BuildContext context) => ListenableBuilder(
    listenable: Listenable.merge([chat, daemon.assistant]),
    builder: (context, _) {
      if ((daemon.assistant.value?.offersOff ?? false) ||
          !offersShown(chat, item)) {
        return const SizedBox.shrink();
      }
      final theme = NushiTheme.of(context);
      return Padding(
        padding: const EdgeInsets.only(top: 12),
        child: LayoutBuilder(
          builder: (context, box) => Wrap(
            spacing: 8,
            runSpacing: 8,
            children: [
              for (final offer in offers)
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
                    onPressed: () => sendAsTyped(daemon, chat, offer),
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

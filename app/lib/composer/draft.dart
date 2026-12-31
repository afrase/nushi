import 'package:flutter/foundation.dart';
import 'package:flutter/widgets.dart';
import 'package:nushi/composer/attached_files.dart';
import 'package:nushi/composer/code_box.dart';
import 'package:nushi/composer/code_box_guard.dart';
import 'package:nushi/composer/command_mode.dart' show asMessage;
import 'package:nushi/composer/replies.dart';
import 'package:nushi/composer/run_text.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart' show ImageData;
import 'package:nushi/images/images.dart';
import 'package:nushi/spelling/spell_check.dart';

/// What the user is writing to a chat: the box's text, the files mentioned
/// with @, the reply cards, the images and the attached files, and the
/// boxes for messages to
/// its subagents. It lives on the chat, not in the view, so switching
/// chats, a peek at Changes or the MCP servers, or a lost connection don't
/// lose it; `Drafts` keeps it on disk too. It notifies on any change.
class Draft extends ChangeNotifier {
  new() {
    for (final l in <Listenable>[
      text,
      replies,
      outputs,
      images,
      files,
      toSubagent,
    ]) {
      l.addListener(notifyListeners);
    }
  }

  final text = ComposerText();
  final mentions = <String>{};
  final Replies replies = ValueNotifier(const []);
  final images = Attachments();

  /// How many cards are on the draft.
  int get cardCount =>
      images.cardCount +
      files.value.length +
      replies.value.length +
      outputs.value.length +
      (toSubagent.value == null ? 0 : 1);

  /// The files attached as file cards (ADR 0091); [images] counts their
  /// reads too ([Attachments.track]).
  final files = ValueNotifier<List<AttachedFile>>(const []);

  /// Adds [r] as a card, unless it's there already (the same comment,
  /// thread or check sent twice); whether it was added.
  bool addReply(Reply r) {
    final now = replies.value;
    if (now.contains(r)) return false;
    replies.value = [...now, r];
    return true;
  }

  /// The outputs of code block runs that ended and of commands run after
  /// `!` (those still running too), as cards; the done ones are sent after
  /// the next message's text ([outputDone]); not saved.
  final outputs = ValueNotifier<List<RunOutput>>(const []);

  /// Puts [more] in the box after what it holds, a blank line between,
  /// the caret at its end (on a line after a code box that ends it), and
  /// takes the focus there, now or as the box is
  /// built (a side chat's quote, the Servers menu's Add server); never
  /// sent by itself. The box is [text], so it lands whether the box is
  /// built or not.
  void append(String more) {
    final now = text.text;
    final joined = now.trim().isEmpty ? more : '${now.trimRight()}\n\n$more';
    text.value = lineAfterBox(
      TextEditingValue(
        text: joined,
        selection: TextSelection.collapsed(offset: joined.length),
      ),
      boxesOf,
    );
    if (focusBox case final focus?) {
      focus();
    } else {
      _focusWhenBuilt = true;
    }
  }

  bool _focusWhenBuilt = false;

  /// Puts the keyboard in the box, now or as it is built (a focus chat
  /// shown by Open).
  void askFocus() {
    if (focusBox case final focus?) {
      focus();
    } else {
      _focusWhenBuilt = true;
    }
  }

  /// Whether text was appended while the box wasn't built, so the box
  /// takes the focus as it's built; asked once.
  bool takeFocusAsked() {
    final asked = _focusWhenBuilt;
    _focusWhenBuilt = false;
    return asked;
  }

  /// [said] as a Markdown quote, a blank line after it: a side chat's
  /// start, from what was selected.
  static String quoted(String said) =>
      '${said.trim().split('\n').map((l) => '> $l').join('\n')}\n\n';

  /// Takes a character typed with nothing that takes text focused (ADR
  /// 0121): the box's, while it's there, which puts it at its end and takes
  /// the focus; whether it took it.
  bool Function(String typed)? typed;

  /// Takes the focus to the box, while it's there, its caret where it
  /// was: the transcript's Vim keys' `i`, `a`, `A` and `I`.
  VoidCallback? focusBox;

  /// The subagent a message taken back was for: its call and type. The
  /// message goes there again.
  final toSubagent = ValueNotifier<(String call, String agent)?>(null);

  /// The box for a message to the subagent of call [call] (its pane's).
  TextEditingController subagentBox(String call) =>
      _subagents[call] ??= ComposerText()..addListener(notifyListeners);
  final _subagents = <String, TextEditingController>{};

  /// There's a message to send: text, an image, a file, a reply card or a
  /// run's output in the box (a subagent's box or a command still running
  /// isn't one).
  bool get hasMessage =>
      text.text.trim().isNotEmpty ||
      images.value.isNotEmpty ||
      files.value.isNotEmpty ||
      replies.value.isNotEmpty ||
      outputs.value.any(outputDone);

  /// The box's message as it is now.
  Outgoing get message => (
    text: text.text.trim(),
    images: images.value,
    files: files.value,
    replies: replies.value,
    outputs: [...outputs.value.where(outputDone)],
    mentions: {...mentions},
    toSubagent: toSubagent.value,
  );

  /// Whether the box's message is still [m]: the same words, and nothing
  /// attached or taken away since.
  bool holds(Outgoing m) {
    final now = message;
    return now.text == m.text &&
        listEquals(now.images, m.images) &&
        listEquals(now.files, m.files) &&
        listEquals(now.replies, m.replies) &&
        listEquals(now.outputs, m.outputs) &&
        now.toSubagent == m.toSubagent;
  }

  /// Takes the box's message out to send, leaving the box empty but for
  /// the commands still running, whose cards wait for the message after.
  Outgoing take() {
    final m = message;
    text.clear();
    images.clear();
    files.value = const [];
    replies.value = const [];
    outputs.value = [...outputs.value.where((o) => !outputDone(o))];
    toSubagent.value = null;
    mentions.clear();
    return m;
  }

  /// Puts back [m], taken to send, when it didn't go, before what was
  /// written since: its text first (still a message in a box with a
  /// command mode, [asMessage]), a blank line after it; its images and
  /// cards in front; its files first, each once; its outputs unless one of
  /// the same run came since; its subagent unless one was picked since.
  void putBack(Outgoing m) {
    final since = text.text.trim();
    final back = [m.text, if (since.isNotEmpty) since].join('\n\n');
    text.text = text.commands ? asMessage(back) : back;
    images.value = [...m.images, ...images.value];
    files.value = [
      ...m.files,
      ...files.value.where((f) => !m.files.contains(f)),
    ];
    replies.value = [...m.replies, ...replies.value];
    outputs.value = [
      ...m.outputs.where((o) => !outputs.value.any((n) => n.key == o.key)),
      ...outputs.value,
    ];
    toSubagent.value ??= m.toSubagent;
    mentions.addAll(m.mentions);
  }

  /// Puts everything written in [from] in this draft, empty: the box's
  /// text where its cursor was, its cards, images, files, outputs, quote,
  /// subagent and subagents' boxes (a side chat kept as a chat). A
  /// command still running stays: its run fills its card in [from]'s
  /// outputs, so a copy here would never see its end.
  void takeFrom(Draft from) {
    text.value = from.text.value;
    mentions.addAll(from.mentions);
    replies.value = from.replies.value;
    images.value = from.images.value;
    files.value = from.files.value;
    outputs.value = [...from.outputs.value.where(outputDone)];
    toSubagent.value = from.toSubagent.value;
    for (final MapEntry(:key, :value) in from._subagents.entries) {
      subagentBox(key).text = value.text;
    }
  }

  /// Nothing written: no text, card or image in any box.
  bool get isEmpty =>
      text.text.trim().isEmpty &&
      replies.value.isEmpty &&
      images.value.isEmpty &&
      files.value.isEmpty &&
      _subagents.values.every((c) => c.text.trim().isEmpty);

  /// The draft as kept: [image] names each image as kept (null: it isn't),
  /// [textOnly] keeps only the boxes' text and the reply cards.
  Map<String, Object?> toJson({
    String? Function(ImageData)? image,
    bool textOnly = false,
  }) {
    final sel = text.selection;
    final subagents = {
      for (final MapEntry(:key, :value) in _subagents.entries)
        if (value.text.trim().isNotEmpty) key: value.text,
    };
    final images = [
      if (!textOnly && image != null)
        for (final i in this.images.value) ?image(i),
    ];
    return {
      if (text.text.isNotEmpty) 'text': text.text,
      if (text.text.isNotEmpty && sel.isValid)
        'cursor': [sel.baseOffset, sel.extentOffset],
      if (replies.value.isNotEmpty)
        'replies': [
          for (final r in replies.value)
            {'quote': r.quote, 'text': r.text, 'from': r.from},
        ],
      if (subagents.isNotEmpty) 'subagents': subagents,
      if (!textOnly) ...{
        if (mentions.isNotEmpty) 'mentions': [...mentions],
        if (images.isNotEmpty) 'images': images,
        // A Mac's files by their paths; the phone's bytes aren't kept.
        if (files.value.where((f) => f.data == null) case final kept
            when kept.isNotEmpty)
          'files': [for (final f in kept) f.path],
        // Under `relay`, its older name, so drafts on disk still load.
        if (toSubagent.value case (final call, final agent)?)
          'relay': [call, agent],
      },
    };
  }

  /// Puts back what [toJson] kept; [image] gives back each image kept. A
  /// caret kept at the end of a code box that ends the text goes on a line
  /// after it, as the box draws its closing fence as nothing.
  void restore(Map<String, Object?> j, {ImageData? Function(String)? image}) {
    if (j['text'] case final String t) {
      final at = switch (j['cursor']) {
        [final int b, final int e] => (
          b.clamp(0, t.length),
          e.clamp(0, t.length),
        ),
        _ => (t.length, t.length),
      };
      text.value = lineAfterBox(
        TextEditingValue(
          text: t,
          selection: TextSelection(baseOffset: at.$1, extentOffset: at.$2),
        ),
        boxesOf,
      );
    }
    if (j['mentions'] case final List<Object?> m) {
      mentions.addAll(m.whereType<String>());
    }
    if (j['replies'] case final List<Object?> rs) {
      replies.value = [
        for (final r in rs.whereType<Map<String, Object?>>())
          if (r case {
            'quote': final String quote,
            'text': final String text,
            'from': final String from,
          })
            (quote: quote, text: text, from: from),
      ];
    }
    if (j['images'] case final List<Object?> names when image != null) {
      images.value = [for (final n in names.whereType<String>()) ?image(n)];
    }
    if (j['files'] case final List<Object?> paths) {
      files.value = [
        for (final p in paths.whereType<String>()) AttachedFile.at(p),
      ];
    }
    // A quote kept before the box took it (drafts from before Draft.append).
    if (j['quote'] case final String q) append(quoted(q));
    if (j['relay'] case [final String call, final String agent]) {
      toSubagent.value = (call, agent);
    }
    if (j['subagents'] case final Map<String, Object?> s) {
      for (final MapEntry(:key, :value) in s.entries) {
        if (value is String) subagentBox(key).text = value;
      }
    }
  }
}

/// A message taken out of a [Draft] to send, as it was in the box (its
/// text trimmed).
typedef Outgoing = ({
  String text,
  List<ImageData> images,
  List<AttachedFile> files,
  List<Reply> replies,
  List<RunOutput> outputs,
  Set<String> mentions,
  (String call, String agent)? toSubagent,
});

/// An agent's question form half answered (QuestionCard): what's picked
/// and written, and the question it's on. It lives on the chat, so a look
/// at another chat or at Settings doesn't lose it.
final class QuestionDraft {
  /// The options picked, by field id.
  final picked = <String, List<String>>{};

  /// The text written, by field id.
  final text = <String, TextEditingController>{};

  /// The question shown (the last is Submit).
  int tab = 0;
}

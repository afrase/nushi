import 'package:markdown_view/markdown_view.dart' show markdownWords;
import 'package:nushi/composer/draft_strip.dart';
import 'package:nushi/composer/replies.dart';
import 'package:nushi/controls/phone_input.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/images/removable.dart';
import 'package:nushi/spelling/spell_check.dart';
import 'package:nushi/spelling/spell_field.dart';
import 'package:nushi/theme/theme.dart';

/// The replies waiting in the composer, as small cards, numbered when
/// there are two or more ([ReplyNumber]): a click opens one to edit its
/// text, and hovering one shows a button that removes it. [onDone] runs
/// when the editing ends (the composer takes the focus back). On a phone
/// each is a [chip].
class ReplyCards extends StatelessWidget {
  const new(this.replies, {required this.onDone, super.key});

  final Replies replies;
  final VoidCallback onDone;

  Future<void> _edit(BuildContext context, int i) async {
    final chat = SpellChat.of(context); // the dialog's route is outside it
    final text = await showDialog<String>(
      context: context,
      builder: (_) => SpellChat(chat, child: _ReplyDialog(replies.value[i])),
    );
    onDone();
    if (text == null) return;
    replies.value = [...replies.value]
      ..[i] = (
        quote: replies.value[i].quote,
        text: text.trim(),
        from: replies.value[i].from,
      );
  }

  void _remove(int i) => replies.value = [...replies.value]..removeAt(i);

  /// Reply [i] on a phone's draft: its number and what it says, or what it
  /// quotes when it says nothing of its own.
  Widget chip(BuildContext context, int i, {required bool alone}) {
    final r = replies.value[i];
    final own = r.text.trim().isNotEmpty;
    final words = own ? r.text : markdownWords(r.quote, lineBreaks: true);
    return DraftChip(
      mark: ReplyNumber.numbered(replies.value.length)
          ? ReplyNumber(i + 1)
          : DraftChip.icon(context, Icons.reply),
      label: words,
      spoken: 'Reply: $words',
      quiet: !own,
      alone: alone,
      onTap: () => _edit(context, i),
      onRemove: () => _remove(i),
    );
  }

  @override
  Widget build(BuildContext context) => Wrap(
    spacing: 6,
    runSpacing: 6,
    children: [
      for (final (i, r) in replies.value.indexed)
        _ReplyCard(
          r,
          // Its place now: the box renumbers as cards come and go, as the
          // message will be written ([withReplies]).
          number: ReplyNumber.numbered(replies.value.length) ? i + 1 : null,
          onTap: () => _edit(context, i),
          onRemove: () => _remove(i),
        ),
    ],
  );
}

class _ReplyCard extends StatelessWidget {
  const new(
    this.reply, {
    required this.onTap,
    required this.onRemove,
    this.number,
  });

  final Reply reply;

  /// Its number in the message, when there are two or more ([ReplyNumber]).
  final int? number;
  final VoidCallback onTap;
  final VoidCallback onRemove;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final r = reply;
    return Hover(
      builder: (context, {required hover}) => Removable(
        onRemove: onRemove,
        fill: t.lifted,
        hover: hover,
        child: SizedBox(
          width: 168,
          height: MediaQuery.textScalerOf(context).scale(68),
          child: Tap(
            onTap: onTap,
            padding: const EdgeInsets.fromLTRB(8, 7, 8, 6),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Row(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  spacing: 5,
                  children: [
                    if (number case final n?) ReplyNumber(n),
                    Expanded(
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          if (r.quote.isNotEmpty)
                            QuoteBlock(
                              r.quote,
                              maxLines: r.text.isEmpty ? 2 : 1,
                              size: 11.5,
                            ),
                          if (r.text.isNotEmpty)
                            Padding(
                              padding: const EdgeInsets.only(top: 2),
                              // Its lines run on, as many as fit.
                              child: Text(
                                r.text.replaceAll(RegExp(r'\s+'), ' '),
                                maxLines: r.quote.isEmpty ? 2 : 1,
                                overflow: TextOverflow.ellipsis,
                                style: theme.ui(t.text, size: 11.5),
                              ),
                            ),
                        ],
                      ),
                    ),
                  ],
                ),
                const Spacer(),
                Text('Reply', style: theme.ui(t.textMuted, size: 11)),
              ],
            ),
          ),
        ),
      ),
    );
  }
}

/// A reply opened from its card: the quote, and its text to edit, which
/// grows as the reply box's does. Save (or Enter) returns the text,
/// Shift-Enter starts a line; Escape keeps it as it was.
class _ReplyDialog extends StatefulWidget {
  const new(this.reply);

  final Reply reply;

  @override
  State<_ReplyDialog> createState() => _ReplyDialogState();
}

class _ReplyDialogState extends State<_ReplyDialog> {
  late final _text = ComposerText()..text = widget.reply.text;

  @override
  void dispose() {
    _text.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    void save() => Navigator.pop(context, _text.text);
    Widget editor = ReplyField(
      _text,
      autofocus: true,
      onEnter: save,
      decoration: const InputDecoration(hintText: 'Your reply'),
    );
    if (TouchTargets.of(context)) {
      // In landscape the reply itself can be taller than the viewport.
      // Keep the text scrolling inside the browser rather than the dialog.
      final mq = MediaQuery.of(context);
      final room = mq.size.height - mq.viewInsets.bottom - mq.padding.vertical;
      editor = ConstrainedBox(
        constraints: BoxConstraints(
          maxHeight: (room / 3).clamp(TouchTargets.size, double.infinity),
        ),
        child: editor,
      );
    }
    return textDialog(
      context,
      'Reply',
      Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.stretch,
        spacing: 12,
        children: [
          ConstrainedBox(
            constraints: const BoxConstraints(maxHeight: 240),
            child: SingleChildScrollView(child: QuoteBlock(widget.reply.quote)),
          ),
          editor,
        ],
      ),
      [
        Button(label: 'Cancel', onPressed: () => Navigator.pop(context)),
        Button(label: 'Save', kind: ButtonKind.primary, onPressed: save),
      ],
    );
  }
}

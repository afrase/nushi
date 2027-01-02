import 'package:nushi/chats/chat.dart';
import 'package:nushi/composer/attached_files.dart';
import 'package:nushi/composer/draft.dart';
import 'package:nushi/composer/draft_strip.dart';
import 'package:nushi/composer/file_cards.dart';
import 'package:nushi/composer/output_card.dart';
import 'package:nushi/composer/reply_cards.dart';
import 'package:nushi/composer/run_text.dart' show RunOutput;
import 'package:nushi/controls/loading.dart';
import 'package:nushi/controls/settled.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart' show ImageData;
import 'package:nushi/images/images.dart';
import 'package:nushi/theme/theme.dart';
import 'package:nushi/transcript/tool_parts.dart' show plainPath;

/// The cards over the box's text: the subagent it goes to, the replies,
/// the outputs, the files and the images of [draft]. Shown only when
/// there are some.
class DraftCards extends StatelessWidget {
  const new(
    this.draft, {
    required this.chat,
    required this.daemon,
    required this.onDone,
    super.key,
    this.inBox = true,
    this.came = false,
  });

  /// Whether they come to a box that was there ([Settled.came]).
  final bool came;

  /// Whether they're in the box, over its text, or over the box.
  final bool inBox;

  final Draft draft;
  final ChatState chat;
  final Daemon daemon;

  /// A reply card done with (the focus back to the box).
  final VoidCallback onDone;

  @override
  Widget build(BuildContext context) => Padding(
    padding: inBox ? AttachedCards.inBox : const EdgeInsets.only(bottom: 6),
    child: TouchTargets.of(context) ? _settled(_strip(context)) : _cards(),
  );

  /// [cards], whose ×s wait a moment as the cards after one gone take its
  /// place.
  Widget _settled(Widget cards) => Settled(
    came: came,
    what: (
      draft.toSubagent.value,
      draft.replies.value.length,
      draft.outputs.value.length,
      draft.files.value.length,
      draft.images.cardCount,
    ),
    child: cards,
  );

  /// A phone's: a line each, in one row.
  Widget _strip(BuildContext context) {
    final replies = ReplyCards(draft.replies, onDone: onDone);
    final images = draft.images.value;
    final alone = draft.cardCount == 1;
    return DraftStrip([
      if (draft.toSubagent.value case (_, final agent)?) ('to', _to(agent)),
      for (final (i, r) in draft.replies.value.indexed)
        (r, replies.chip(context, i, alone: alone)),
      for (final o in draft.outputs.value) (o.key, _output(o)),
      for (final f in draft.files.value)
        (
          f,
          DraftChip(
            mark: DraftChip.icon(context, fileKindIcon(f.name)),
            label: plainPath(f.name),
            spoken: '${plainPath(f.name)}, ${fileCardDetail(f)}',
            alone: alone,
            onRemove: () => _removeFile(draft, f),
          ),
        ),
      for (final (i, image) in images.indexed)
        (
          ObjectKey(image),
          _image(
            context,
            image,
            images.length == 1 ? 'Image' : 'Image ${i + 1}',
            i,
          ),
        ),
      for (final cancel in draft.images.pending)
        (
          cancel,
          DraftChip(
            mark: const BusySpinner(size: 16),
            label: 'Image',
            spoken: 'Loading image',
            onRemove: cancel,
          ),
        ),
    ]);
  }

  /// An image by name, not drawn small: a tap shows it large.
  Widget _image(BuildContext context, ImageData image, String name, int i) =>
      DraftChip(
        mark: DraftChip.icon(context, Icons.image_outlined),
        label: name,
        spoken: name,
        onTap: () => showImagePreview(context, attachedImage(image)),
        onRemove: () => draft.images.removeAt(i),
      );

  Widget _to(String agent) => _ToChip(
    'To $agent, through ${chat.agentName}',
    onRemove: () => draft.toSubagent.value = null,
  );

  Widget _output(RunOutput o) => OutputCard(
    o,
    chat: chat,
    daemon: daemon,
    onRemove: () =>
        draft.outputs.value = [...draft.outputs.value.where((n) => n != o)],
  );

  Widget _cards() => AttachedCards(
    draft,
    before: [
      if (draft.toSubagent.value case (_, final agent)?) _to(agent),
      // Only when there are some: an empty one still takes a spacing,
      // which put the first row 6pt right of the rows wrapped under it.
      if (draft.replies.value.isNotEmpty)
        ReplyCards(draft.replies, onDone: onDone),
      for (final o in draft.outputs.value) _output(o),
    ],
  );
}

void _removeFile(Draft draft, AttachedFile f) =>
    draft.files.value = [...draft.files.value.where((n) => n != f)];

/// Removable file and image cards for the desktop composer. A chat can add
/// reply and output cards [before] them. A local draft can show missing
/// images [after] them.
class AttachedCards extends StatelessWidget {
  const new(
    this.draft, {
    super.key,
    this.before = const [],
    this.after = const [],
  });

  final Draft draft;
  final List<Widget> before;
  final List<Widget> after;

  /// Padding for cards inside the composer, above the text.
  static const inBox = EdgeInsets.fromLTRB(6, 8, 6, 4);

  @override
  Widget build(BuildContext context) => Wrap(
    spacing: 6,
    runSpacing: 6,
    children: [
      ...before,
      for (final f in draft.files.value)
        FileCard(f, onRemove: () => _removeFile(draft, f)),
      if (draft.images.cardCount > 0)
        Thumbnails(
          draft.images.value,
          pending: draft.images.pending,
          onRemove: draft.images.removeAt,
        ),
      ...after,
    ],
  );
}

/// Whom the box's message is for, when not the chat's agent: a pill on the
/// card's lifted fill, with its ×.
class _ToChip extends StatelessWidget {
  const new(this.label, {required this.onRemove});

  final String label;
  final VoidCallback onRemove;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    return Container(
      padding: const EdgeInsets.only(left: 10, right: 2),
      decoration: BoxDecoration(
        color: t.lifted,
        borderRadius: BorderRadius.circular(NushiTheme.pill),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          Flexible(
            child: Text(
              label,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: theme.ui(t.text, size: 12),
            ),
          ),
          IconTap(Icons.close, size: 13, tooltip: 'Remove', onTap: onRemove),
        ],
      ),
    );
  }
}

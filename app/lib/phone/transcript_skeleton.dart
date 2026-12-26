import 'package:nushi/chats/chat.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/phone/ui.dart';
import 'package:nushi/theme/theme.dart';

/// What shows while a chat's transcript is on its way, or fills in unseen
/// to where it was left: the shape of a conversation, never a blank
/// screen, with how much is built once that is known ([percent]); after a
/// failed try, that it's trying again. The words come first: the shapes
/// over them are those there's room for, each whole, none on a phone on
/// its side with the keyboard up.
class TranscriptSkeleton extends StatelessWidget {
  const new(this.chat, {super.key, this.percent});

  final ChatState chat;
  final int? percent;

  /// Each shape's key.
  @visibleForTesting
  static const Key shape = ValueKey(#shape);

  /// A turn's shapes, top to bottom: how much of the width each takes, its
  /// height and the room under it; the first is your message, at the
  /// right.
  static const List<(double, double, double)> _turn = [
    (0.6, 36, 16),
    (0.95, 12, 8),
    (0.85, 12, 8),
    (0.5, 12, 16),
    (0.7, 28, 24),
  ];
  static const _turns = 3;

  @override
  Widget build(BuildContext context) {
    final t = NushiTheme.of(context).t;
    final words = Row(
      children: [
        const PhoneSpinner(),
        const SizedBox(width: 10),
        Expanded(
          child: Text(
            chat.loadError.isNotEmpty
                ? "Couldn't load it yet: trying again"
                : percent == null
                ? 'Loading the chat…'
                : 'Loading the chat… $percent%',
            style: phoneText(context, size: 13, color: t.textSecondary),
          ),
        ),
      ],
    );
    return Semantics(
      label: percent == null
          ? 'Loading the chat'
          : 'Loading the chat, $percent%',
      child: Padding(
        padding: const EdgeInsets.symmetric(horizontal: 20),
        child: LayoutBuilder(
          builder: (context, box) => Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Flexible(
                child: LayoutBuilder(
                  builder: (context, room) => Column(
                    mainAxisSize: MainAxisSize.min,
                    crossAxisAlignment: CrossAxisAlignment.stretch,
                    children: _shapes(t, room.maxHeight),
                  ),
                ),
              ),
              // Taller than all there is, they scroll.
              ConstrainedBox(
                constraints: BoxConstraints(maxHeight: box.maxHeight),
                child: SingleChildScrollView(primary: false, child: words),
              ),
            ],
          ),
        ),
      ),
    );
  }

  /// The shapes that fit in [room], from the top.
  static List<Widget> _shapes(Tokens t, double room) {
    const top = 16.0;
    final out = <Widget>[const SizedBox(height: top)];
    var left = room - top;
    for (var turn = 0; turn < _turns; turn++) {
      for (final (i, (width, height, under)) in _turn.indexed) {
        left -= height + under;
        if (left < 0) return out.length == 1 ? const [] : out;
        final mine = i == 0;
        out.add(
          Padding(
            padding: EdgeInsets.only(bottom: under),
            child: FractionallySizedBox(
              alignment: mine ? Alignment.centerRight : Alignment.centerLeft,
              widthFactor: width,
              child: Container(
                key: shape,
                height: height,
                decoration: BoxDecoration(
                  color: t.raised,
                  borderRadius: BorderRadius.circular(
                    mine ? NushiTheme.panel : NushiTheme.tag,
                  ),
                ),
              ),
            ),
          ),
        );
      }
    }
    return out;
  }
}

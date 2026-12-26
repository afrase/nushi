import 'dart:math' show max, min;

import 'package:nushi/chats/go_to_chat.dart';
import 'package:nushi/controls/controls.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/theme/theme.dart';
import 'package:nushi/transcript/from_chat_label.dart' show oneLine;

/// The titles of the chats a call changed, under its row: each a link to
/// its chat where the app has it, up to [most] lines, then "and 5 more".
/// [chats] are their ids and the titles the call's answer gave, the ones
/// that matter most first. [daemon] null, as for deleted chats, they are
/// plain text: nothing is there to open.
class ChatTitles extends StatelessWidget {
  const new(this.chats, {super.key, this.daemon});

  final List<(String, String)> chats;
  final Daemon? daemon;

  static const most = 3;
  static const _size = 12.0;
  static const _gap = 4.0;

  @override
  Widget build(BuildContext context) {
    final daemon = this.daemon;
    if (daemon == null) return _build(context);
    // A chat renamed, or gone since.
    return ListenableBuilder(
      listenable: daemon,
      builder: (context, _) => ListenableBuilder(
        listenable: Listenable.merge([
          for (final (id, _) in chats) daemon.chatOf(id),
        ]),
        builder: (context, _) => _build(context),
      ),
    );
  }

  Widget _build(BuildContext context) => LayoutBuilder(
    builder: (context, box) {
      final theme = NushiTheme.of(context);
      final style = theme.ui(theme.t.textMuted, size: _size);
      final daemon = this.daemon;
      final titles = [
        for (final (id, title) in chats)
          if (daemon != null)
            chatTitleOf(daemon, id, fallback: title)
          else
            title,
      ];
      final shown = _shown(context, titles, style, box.maxWidth);
      final rest = titles.length - shown;
      Widget words(String text) =>
          Text(text, maxLines: 1, softWrap: false, style: style);
      return Wrap(
        spacing: _gap,
        // A link's room for a finger spaces the phone's lines.
        runSpacing: TouchTargets.of(context) ? 0 : 2,
        crossAxisAlignment: WrapCrossAlignment.center,
        children: [
          for (final (i, title) in titles.take(shown).indexed)
            Row(
              mainAxisSize: MainAxisSize.min,
              children: [
                Flexible(
                  child: oneLine(
                    daemon == null || daemon.chatOf(chats[i].$1) == null
                        ? Text(title, style: style)
                        : LinkText(
                            title,
                            size: _size,
                            tooltip: 'Open $title',
                            onTap: () => goToChat(context, daemon, chats[i].$1),
                          ),
                  ),
                ),
                if (i < shown - 1) words(','),
              ],
            ),
          if (rest > 0) words('and $rest more'),
        ],
      );
    },
  );

  /// How many of [titles] stand in [most] lines of [width], what the rest
  /// are counted with included; one at least.
  static int _shown(
    BuildContext context,
    List<String> titles,
    TextStyle style,
    double width,
  ) {
    final drawn = DefaultTextStyle.of(context).style.merge(style);
    final painter = TextPainter(
      textDirection: TextDirection.ltr,
      textScaler: MediaQuery.textScalerOf(context),
      maxLines: 1,
    );
    double wide(String text) {
      painter
        ..text = TextSpan(text: text, style: drawn)
        ..layout();
      // A hair more than it takes, so that no line is counted a word short.
      return min(painter.width + 1, width);
    }

    // On the phone a link is a finger wide at least.
    final least = TouchTargets.of(context)
        ? TouchTargets.size + wide(',')
        : 0.0;
    final widths = [for (final t in titles) max(wide('$t,'), least)];
    var shown = titles.length;
    for (; shown > 1; shown--) {
      final rest = titles.length - shown;
      final all = [...widths.take(shown), if (rest > 0) wide('and $rest more')];
      var lines = 1;
      var at = 0.0;
      for (final w in all) {
        if (at > 0 && at + _gap + w > width) {
          lines++;
          at = w;
        } else {
          at += (at > 0 ? _gap : 0) + w;
        }
      }
      if (lines <= most) break;
    }
    painter.dispose();
    return shown;
  }
}

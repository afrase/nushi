import 'package:nushi/controls/tab_line.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/theme/theme.dart';

export 'package:nushi/controls/tab_line.dart';

// The app's one look for tabs (ADR 0071): plain text, the one showing in the
// primary color with a line under it, no box and no tint. The preview pane's
// file tabs (`pane_tabs.dart`) are drawn from these pieces too.

/// The color of a tab's text: the primary text on the one [showing], the
/// others muted, a step up under the pointer.
Color tabText(Tokens t, {required bool showing, required bool hover}) => showing
    ? t.text
    : hover
    ? t.textSecondary
    : t.textMuted;

/// A dot at a tab's label's top right in its color, and its tab's tooltip
/// saying why: something on that page wants a look.
typedef TabMark = ({Color color, String tip});

/// One of a few views of the same thing (`Chat | Changes`), as labels. It
/// measures what [Segmented] measures for the same labels, so a row built
/// around that width keeps it (the chat header's fold, ADR 0071). A value a
/// form saves or sends stays a [Segmented]: it isn't a place to go.
class PlainTabs<T> extends StatelessWidget {
  const new({
    required this.value,
    required this.tabs,
    required this.onChanged,
    super.key,
    this.fill = false,
    this.marks = const {},
  });

  final T value;
  final List<(T, String)> tabs;
  final ValueChanged<T> onChanged;

  /// The tabs with a dot ([TabMark]), by value. A dot takes no room of its
  /// own: as it comes and goes, no tab moves.
  final Map<T, TabMark> marks;

  /// Takes the height of its row, so the line lies on the row's bottom
  /// border as the file tabs' does. Off the pill's height is kept.
  final bool fill;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final row = Padding(
      padding: const EdgeInsets.symmetric(horizontal: 3),
      child: TabLine(
        value: value,
        child: Row(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: fill
              ? CrossAxisAlignment.stretch
              : CrossAxisAlignment.center,
          children: [
            for (final (v, text) in tabs)
              _marked(
                context,
                marks[v],
                Semantics(
                  selected: v == value,
                  child: Pressable(
                    onTap: () => onChanged(v),
                    builder: (context, look) => Container(
                      foregroundDecoration: focusRing(t, look),
                      child: TabFace(
                        showing: v == value,
                        id: v,
                        child: Container(
                          alignment: fill ? Alignment.center : null,
                          padding: const EdgeInsets.symmetric(
                            horizontal: 10,
                            vertical: 4,
                          ),
                          child: _withDot(
                            marks[v],
                            Text(
                              text,
                              style: theme.ui(
                                tabText(
                                  t,
                                  showing: v == value,
                                  hover: look.hover,
                                ),
                                size: 12,
                              ),
                            ),
                          ),
                        ),
                      ),
                    ),
                  ),
                ),
              ),
          ],
        ),
      ),
    );
    return fill ? SizedBox(height: double.infinity, child: row) : row;
  }

  /// [tab] with its mark's tooltip, when it has one.
  static Widget _marked(BuildContext context, TabMark? mark, Widget tab) =>
      mark == null ? tab : tooltip(context, mark.tip, tab);

  /// [label] with [mark]'s dot over its top right corner.
  static Widget _withDot(TabMark? mark, Widget label) {
    if (mark == null) return label;
    return Stack(
      clipBehavior: Clip.none,
      children: [
        label,
        Positioned(top: -1, right: -8, child: TabDot(mark.color)),
      ],
    );
  }
}

/// A tab's dot ([TabMark]): 6 across, in [color].
class TabDot extends StatelessWidget {
  const new(this.color, {super.key});

  final Color color;

  @override
  Widget build(BuildContext context) => Container(
    width: 6,
    height: 6,
    decoration: BoxDecoration(color: color, shape: BoxShape.circle),
  );
}

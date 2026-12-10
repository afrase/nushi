// The gallery's skeleton sheet: content on its way (docs/design.md's
// Waiting words), its pieces on each surface they lie on, still and with
// the shimmer's band held at two points of its sweep (`Shimmer.still`).
// `gallery_test.dart` keeps it as goldens.
import 'package:nushi/controls/skeleton.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/theme/theme.dart';

/// Where the band is held in each column, none for the still one.
const _columns = <(String, double?)>[
  ('still', null),
  ('sweep at 0.3', 0.3),
  ('sweep at 0.55', 0.55),
];

/// The pieces as a widget's rows show them: a title's line, a row of a
/// dot, a name and a switch, a short line of small print.
Widget _pieces() => const Column(
  crossAxisAlignment: CrossAxisAlignment.start,
  children: [
    Skeleton.line(widthFactor: 0.8),
    Row(
      children: [
        Skeleton.block(width: 7, height: 7, radius: NushiTheme.pill),
        SizedBox(width: 6),
        Expanded(child: Skeleton.line(size: 12, widthFactor: 0.6)),
        Skeleton.block(width: 36, height: 20, radius: NushiTheme.pill),
      ],
    ),
    Skeleton.line(size: 11.5, width: 96),
    Skeleton.line(size: 11.5, width: 140, code: true),
  ],
);

/// The sheet's rows: each surface, still and swept.
List<Widget> skeletonRows() => [
  for (final (name, surface) in <(String, Color Function(Tokens))>[
    ('on a card (raised)', (t) => t.raised),
    ('on a pane (base)', (t) => t.base),
    ('on the window (the sidebar)', (t) => t.window),
  ])
    Builder(
      builder: (context) {
        final theme = NushiTheme.of(context);
        final on = surface(theme.t);
        return Padding(
          padding: const EdgeInsets.symmetric(vertical: 8),
          child: Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              SizedBox(
                width: 190,
                child: Text(name, style: theme.ui(theme.t.textMuted)),
              ),
              for (final (label, at) in _columns)
                Padding(
                  padding: const EdgeInsets.only(right: 16),
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    spacing: 4,
                    children: [
                      Text(
                        label,
                        style: theme.ui(theme.t.textMuted, size: 11.5),
                      ),
                      Container(
                        width: 220,
                        padding: const EdgeInsets.all(12),
                        decoration: BoxDecoration(
                          color: on,
                          borderRadius: BorderRadius.circular(NushiTheme.card),
                        ),
                        child: at == null
                            ? Shimmer(on: on, later: false, child: _pieces())
                            : Shimmer.still(at, on: on, child: _pieces()),
                      ),
                    ],
                  ),
                ),
            ],
          ),
        );
      },
    ),
];

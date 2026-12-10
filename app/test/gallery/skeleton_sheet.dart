// The gallery's skeleton sheet: content on its way (docs/design.md's
// Content on its way is its shape), its pieces on each surface they lie
// on: still under Reduce Motion (as the gallery draws), then two groups
// side by side moving, as a still frame stops the shimmer
// (`Shine.stopAt`), its band in the window's coordinates lighting both
// as one. `gallery_test.dart` keeps it as goldens.
import 'package:nushi/controls/skeleton.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/theme/theme.dart';

/// Each group's heading, and whether it moves.
const _groups = [('Reduce Motion', false), ('Moving', true), ('', true)];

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
  ],
);

/// The sheet's rows: each surface's groups.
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
              for (final (label, moving) in _groups)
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
                        child: MediaQuery(
                          data: MediaQuery.of(context)
                              .copyWith(disableAnimations: !moving),
                          child: Shimmer(
                            on: on,
                            later: false,
                            child: _pieces(),
                          ),
                        ),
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

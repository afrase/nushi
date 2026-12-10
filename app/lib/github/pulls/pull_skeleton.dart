import 'package:nushi/controls/skeleton.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/github/pulls/pull_header.dart' show pullPad;
import 'package:nushi/theme/theme.dart';

/// The Pull request tab before its pull request was ever read: its head
/// (a pill, the title, the branches) and the merge status card's rows as
/// skeletons in the tab's column, so the page's shape is there at once
/// (its cards) and its pieces past `Waits.loading`. The head's pieces
/// sweep on the pane, each card's on the card, never the card itself.
class PullSkeleton extends StatelessWidget {
  const new({super.key});

  @override
  Widget build(BuildContext context) {
    final t = NushiTheme.of(context).t;
    Widget box(List<Widget> parts) => DecoratedBox(
      decoration: cardBox(t),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: parts,
      ),
    );
    return Semantics(
      label: 'Loading the pull request',
      child: ExcludeSemantics(
        child: LayoutBuilder(
          builder: (context, size) => ListView(
            padding: EdgeInsets.fromLTRB(
              pullPad(size.maxWidth),
              68,
              pullPad(size.maxWidth),
              16,
            ),
            physics: const NeverScrollableScrollPhysics(),
            children: [
              Shimmer(
                on: t.base,
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    const FractionallySizedBox(
                      alignment: Alignment.centerLeft,
                      widthFactor: 0.5,
                      child: Skeleton.block(width: double.infinity, height: 20),
                    ),
                    const SizedBox(height: 12),
                    const Row(
                      spacing: 8,
                      children: [
                        Skeleton.block(width: 52, height: 18),
                        Skeleton.block(width: 140, height: 14),
                        Skeleton.block(width: 160, height: 14),
                      ],
                    ),
                    const SizedBox(height: 20),
                    Row(
                      spacing: 16,
                      children: [
                        for (final w in const [64.0, 70.0, 70.0, 96.0])
                          Skeleton.block(width: w, height: 12),
                      ],
                    ),
                  ],
                ),
              ),
              const SizedBox(height: 24),
              box([
                const Padding(
                  padding: EdgeInsets.all(12),
                  child: Shimmer(
                    child: Row(
                      spacing: 12,
                      children: [
                        Skeleton.block(width: 32, height: 32),
                        Expanded(
                          child: Column(
                            crossAxisAlignment: CrossAxisAlignment.start,
                            spacing: 6,
                            children: [
                              Skeleton.block(width: 140, height: 12),
                              Skeleton.block(width: 260, height: 9),
                            ],
                          ),
                        ),
                        Skeleton.block(width: 150, height: 28),
                      ],
                    ),
                  ),
                ),
                Divider(height: 1, thickness: 1, color: t.line),
                Padding(
                  padding: const EdgeInsets.all(12),
                  child: Shimmer(
                    child: Row(
                      spacing: 24,
                      children: [
                        for (var i = 0; i < 3; i++)
                          const Expanded(
                            child: Column(
                              crossAxisAlignment: CrossAxisAlignment.start,
                              spacing: 10,
                              children: [
                                Skeleton.block(width: 110, height: 11),
                                Skeleton.block(
                                  width: double.infinity,
                                  height: 6,
                                ),
                              ],
                            ),
                          ),
                      ],
                    ),
                  ),
                ),
              ]),
              const SizedBox(height: 20),
              box([
                Padding(
                  padding: const EdgeInsets.all(16),
                  child: Shimmer(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      spacing: 8,
                      children: [
                        for (final f in [0.9, 0.75, 0.6])
                          FractionallySizedBox(
                            widthFactor: f,
                            child: const Skeleton.block(
                              width: double.infinity,
                              height: 10,
                            ),
                          ),
                      ],
                    ),
                  ),
                ),
              ]),
            ],
          ),
        ),
      ),
    );
  }
}

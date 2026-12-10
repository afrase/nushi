import 'package:nushi/chats/status.dart' show ChatDot;
import 'package:nushi/controls/skeleton.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/projects/project_tile.dart';
import 'package:nushi/settings/settings.dart';
import 'package:nushi/sidebar/arrangement.dart';
import 'package:nushi/sidebar/sidebar.dart';
import 'package:nushi/theme/theme.dart';

/// The sidebar's chats before the daemon has listed them (each launch):
/// a group's header (none when the chats aren't grouped) and [rows] chat
/// rows as skeletons, at a header's
/// and a row's padding and height, on the window's fill. How many chats
/// there are is unknown, so a fixed few; past `Waits.loading` only, so a
/// quick list shows with no flash.
class SidebarLoading extends StatelessWidget {
  const new({super.key});

  /// How many chat rows it shows.
  static const rows = 5;

  @override
  Widget build(BuildContext context) => ValueListenableBuilder(
    valueListenable: sidebarGroupBy,
    builder: (context, _, _) => _rows(context),
  );

  Widget _rows(BuildContext context) => Shimmer(
    on: NushiTheme.of(context).t.window,
    child: Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        // A group's header: a project's tile and its name. Ungrouped, the
        // gap GroupedChats keeps in its place.
        if (sidebarGroupBy.value == GroupBy.none)
          const SizedBox(height: 6)
        else
          const Padding(
            padding: EdgeInsets.fromLTRB(
              Sidebar.start + Sidebar.rowPad,
              10,
              Sidebar.end + 2,
              0,
            ),
            child: SizedBox(
              height: 26,
              child: Row(
                children: [
                  Skeleton.block(
                    width: ProjectTile.small,
                    height: ProjectTile.small,
                  ),
                  SizedBox(width: 6),
                  Skeleton.line(size: 11.5, width: 88),
                ],
              ),
            ),
          ),
        for (var i = 0; i < rows; i++)
          Padding(
            padding: const EdgeInsets.fromLTRB(
              Sidebar.start,
              Sidebar.rowGap / 2,
              Sidebar.end,
              Sidebar.rowGap / 2,
            ),
            child: Padding(
              padding: const EdgeInsets.symmetric(horizontal: Sidebar.rowPad),
              child: SizedBox(
                height: Sidebar.rowHeight,
                child: Row(
                  children: [
                    // A chat's dot in its room, as ChatDot draws it.
                    const Padding(
                      padding: EdgeInsets.all(ChatDot.size * 0.3),
                      child: Skeleton.block(
                        width: ChatDot.size,
                        height: ChatDot.size,
                        radius: NushiTheme.pill,
                      ),
                    ),
                    const SizedBox(width: 8),
                    const Skeleton.block(width: 14, height: 14),
                    const SizedBox(width: 8),
                    // Titles of a few widths, as a list's are.
                    Expanded(
                      child: Skeleton.line(
                        widthFactor: const [0.75, 0.5, 0.85, 0.6, 0.7][i % 5],
                      ),
                    ),
                  ],
                ),
              ),
            ),
          ),
      ],
    ),
  );
}

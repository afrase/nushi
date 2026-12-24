import 'dart:math';

import 'package:nushi/controls/plain_tabs.dart';
import 'package:nushi/controls/skeleton.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/settings/history_table.dart';
import 'package:nushi/settings/settings_rows.dart';
import 'package:nushi/theme/theme.dart';

/// Chat history's filters, with their counts (Deleted chats only when
/// there are some), and its search; the search under the filters when
/// narrow.
class HistoryToolbar extends StatelessWidget {
  const new({
    required this.search,
    required this.filter,
    required this.counts,
    required this.onFilter,
    super.key,
  });

  final TextEditingController search;
  final HistoryFilter filter;
  final Map<HistoryFilter, int> counts;
  final ValueChanged<HistoryFilter> onFilter;

  static const Map<HistoryFilter, String> _labels = {
    HistoryFilter.all: 'All',
    HistoryFilter.archived: 'Archived',
    HistoryFilter.gone: 'Read-only',
    HistoryFilter.leftover: 'Deleted chats',
  };

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final field = SizedBox(
      height: 26,
      child: TextField(
        controller: search,
        style: theme.ui(t.text, size: 12),
        decoration: InputDecoration(
          isDense: true,
          hintText: 'Search titles and folders',
          prefixIcon: Icon(Icons.search, size: 14, color: t.textMuted),
          prefixIconConstraints: const BoxConstraints(minWidth: 26),
        ),
      ),
    );
    final filters = PlainTabs(
      value: filter,
      tabs: [
        for (final f in HistoryFilter.values)
          if (f != HistoryFilter.leftover || counts[f]! > 0)
            (f, '${_labels[f]}  ${counts[f]}'),
      ],
      onChanged: onFilter,
    );
    return Padding(
      padding: const EdgeInsets.only(bottom: 10),
      child: LayoutBuilder(
        builder: (context, box) => box.maxWidth >= 600
            ? Row(
                children: [
                  filters,
                  const Spacer(),
                  SizedBox(width: 220, child: field),
                ],
              )
            : Column(
                spacing: 8,
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  SingleChildScrollView(
                    scrollDirection: Axis.horizontal,
                    child: filters,
                  ),
                  field,
                ],
              ),
      ),
    );
  }
}

/// Under the table while rows are picked: how many and their size, and
/// clearing them together.
class HistorySelectionBar extends StatelessWidget {
  const new(
    this.picked, {
    required this.onDeselect,
    required this.onClear,
    super.key,
  });

  final List<HistoryRow> picked;
  final VoidCallback onDeselect;
  final VoidCallback onClear;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final n = picked.length;
    return Container(
      height: 48,
      decoration: BoxDecoration(
        border: Border(top: BorderSide(color: t.line)),
      ),
      child: Row(
        spacing: 8,
        children: [
          Expanded(
            child: Text(
              '$n selected, '
              '${diskSize(picked.fold(0, (s, r) => s + r.bytes))}',
              style: theme.ui(t.text),
            ),
          ),
          Button(label: 'Deselect', onPressed: onDeselect),
          Button(
            label: 'Clear $n ${n == 1 ? 'copy' : 'copies'}…',
            kind: ButtonKind.destructive,
            onPressed: onClear,
          ),
        ],
      ),
    );
  }
}

/// Under the page, always in sight, when the table takes more than one
/// page: which rows show, and the pages either way. Its buttons stay
/// where they are from page to page, so one can be pressed again.
class HistoryPager extends StatelessWidget {
  const new({
    required this.page,
    required this.rows,
    required this.onPage,
    super.key,
  });

  /// The page that shows, from 0.
  final int page;

  /// How many rows there are on all the pages.
  final int rows;
  final ValueChanged<int> onPage;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final pages = historyPages(rows);
    final first = page * historyPageRows + 1;
    final last = min(rows, first + historyPageRows - 1);
    final zeros = '0' * '$pages'.length;
    final style = theme
        .ui(t.textSecondary, size: 12)
        .copyWith(fontFeatures: const [FontFeature.tabularFigures()]);
    return Container(
      height: 48,
      decoration: BoxDecoration(
        border: Border(top: BorderSide(color: t.line)),
      ),
      child: Row(
        spacing: 8,
        children: [
          Expanded(
            child: Text(
              first == last ? '$last of $rows' : '$first to $last of $rows',
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: style,
            ),
          ),
          Button(
            label: 'Previous',
            onPressed: page == 0 ? null : () => onPage(page - 1),
          ),
          // As wide on every page: figures are one width, so zeros keep the
          // room of the last page's.
          Stack(
            alignment: Alignment.center,
            children: [
              ExcludeSemantics(
                child: Visibility.maintain(
                  visible: false,
                  child: Text('Page $zeros of $zeros', style: style),
                ),
              ),
              Text('Page ${page + 1} of $pages', style: style),
            ],
          ),
          Button(
            label: 'Next',
            onPressed: page == pages - 1 ? null : () => onPage(page + 1),
          ),
        ],
      ),
    );
  }
}

/// The table while the daemon hasn't answered: rows that are coming, as
/// skeletons, past `Waits.loading` (its section waits itself). Each row's
/// pieces sweep, not the group's card.
class HistoryLoading extends StatelessWidget {
  const new({super.key});

  @override
  Widget build(BuildContext context) => Semantics(
    key: const ValueKey('history-loading'),
    label: 'Loading',
    child: ExcludeSemantics(
      child: SettingsGroup(
        children: [
          for (var i = 0; i < 6; i++)
            SizedBox(
              height: historyRowHeight,
              child: Padding(
                padding: const EdgeInsets.symmetric(horizontal: 12),
                child: Shimmer(
                  later: false,
                  child: Row(
                    children: [
                      Skeleton.block(
                        width: const [220.0, 160.0, 260.0][i % 3],
                        height: 10,
                      ),
                      const Spacer(),
                      const Skeleton.block(width: 48, height: 10),
                      const SizedBox(width: 24),
                      const Skeleton.block(width: 56, height: 10),
                    ],
                  ),
                ),
              ),
            ),
        ],
      ),
    ),
  );
}

import 'package:flutter/services.dart';
import 'package:nushi/controls/freshness.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/keys/keys.dart';
import 'package:nushi/theme/theme.dart';
import 'package:nushi/window/panes.dart';

/// GitHub and Jira share the main pane's title and end buttons. Filters
/// have the space between them, even when the refresh line appears.
class ServiceHeader extends StatelessWidget {
  const new({
    required this.title,
    required this.filters,
    required this.fresh,
    required this.lineStill,
    required this.onRefresh,
    required this.onClose,
    super.key,
  });

  final String title;
  final List<Widget> filters;
  final Freshness? fresh;
  final bool lineStill;
  final VoidCallback onRefresh;
  final VoidCallback onClose;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    return PaneHeader(
      plain: true,
      end: PaneHeader.buttonsEnd,
      lead: Row(
        children: [
          Text(
            title,
            style: theme.ui(theme.t.text, size: 14, weight: FontWeight.w600),
          ),
          const SizedBox(width: 12),
          Expanded(child: Row(children: filters)),
        ],
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          if (fresh?.lineText(
                context,
                short: MediaQuery.sizeOf(context).width < 1000,
                still: lineStill,
              )
              case final line?)
            Padding(padding: const EdgeInsets.only(right: 8), child: line),
          IconTap(
            Icons.refresh,
            padding: IconTap.header,
            tooltip: withKey('Refresh', cmdLabel(LogicalKeyboardKey.keyR)),
            onTap: onRefresh,
          ),
          IconTap(
            Icons.close,
            padding: IconTap.header,
            tooltip: withKey('Close', 'Esc'),
            onTap: onClose,
          ),
        ],
      ),
    );
  }
}

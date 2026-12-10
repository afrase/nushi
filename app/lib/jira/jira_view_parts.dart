import 'package:flutter/services.dart';
import 'package:nushi/controls/ask_text.dart';
import 'package:nushi/controls/freshness.dart';
import 'package:nushi/controls/menu.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/keys/keys.dart';
import 'package:nushi/theme/theme.dart';
import 'package:nushi/window/panes.dart';

/// Asks which board's active sprint is the sprint list.
Future<JiraBoard?> pickBoard(BuildContext context, List<JiraBoard> boards) =>
    showDialog<JiraBoard>(
      context: context,
      builder: (context) => nushiDialog(
        'Sprint board',
        Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            for (final b in boards)
              Tap(
                onTap: () => Navigator.pop(context, b),
                padding: const EdgeInsets.all(6),
                child: Text('${b.name}, ${b.project}'),
              ),
            if (boards.isEmpty) const Text('No boards on this site'),
          ],
        ),
        [Button(label: 'Cancel', onPressed: () => Navigator.pop(context))],
      ),
    );

/// Asks a saved search's name; null when cancelled, empty when saved
/// without one.
Future<String?> askName(BuildContext context) => askText(
  context,
  title: 'Save the search',
  action: 'Save',
  hint: 'Name',
  allowEmpty: true,
);

/// A status's color by its category: to do, in progress, done.
Color statusColor(Tokens t, String category) => switch (category) {
  'done' => t.done,
  'indeterminate' => t.running,
  _ => t.textMuted,
};

/// The fill behind a status in [statusColor]'s ink: the state's soft tint,
/// or a control's fill for one that asks for nothing (ADR 0111).
Color statusSoft(Tokens t, String category) => switch (category) {
  'done' => t.doneSoft,
  'indeterminate' => t.accentSoft,
  _ => t.lifted,
};

/// No site to show: where to add one, or why the sites couldn't be listed
/// ([error]), with Try again ([onRetry]).
class NoSite extends StatelessWidget {
  const new(this.daemon, {super.key, this.error, this.onRetry});

  final Daemon daemon;
  final String? error;
  final Future<void> Function()? onRetry;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    if (error case final e?) {
      return Center(
        child: Column(
          mainAxisSize: MainAxisSize.min,
          spacing: 8,
          children: [
            Text(
              e,
              textAlign: TextAlign.center,
              style: theme.ui(theme.t.crashed),
            ),
            Button(label: 'Try again', onPressed: onRetry),
          ],
        ),
      );
    }
    return Center(
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          Text('Add a Jira site in ', style: theme.ui(theme.t.textMuted)),
          LinkText(
            'Settings › Jira',
            onTap: () => daemon.openSettings(section: SettingsSection.jira),
          ),
        ],
      ),
    );
  }
}

/// The view's bar: the site shown (a menu of the others and, with several,
/// "All sites": [site] null), Refresh, Close.
class JiraBar extends StatelessWidget {
  const new({
    required this.sites,
    required this.site,
    required this.fresh,
    required this.onSite,
    required this.onRefresh,
    required this.onClose,
    this.lineStill = false,
    super.key,
  });

  final List<JiraSite> sites;
  final JiraSite? site;

  /// How fresh the list is: its line, left of Refresh; null while an
  /// issue shows, which says its own.
  final Freshness? fresh;

  /// Whether the line's words stand still: a first load, whose skeleton
  /// is the wait's one moving cue (past `Waits.loading`; nothing moves
  /// before).
  final bool lineStill;
  final void Function(String? id) onSite;

  /// Refresh: the line (the list's, or the open issue's) says it's
  /// asked, so the button doesn't wait on it as well (ADR 0153).
  final VoidCallback onRefresh;
  final VoidCallback onClose;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    return PaneHeader(
      plain: true,
      inset: 20,
      end: 8,
      lead: Row(
        children: [
          Text('Jira', style: theme.ui(t.text, weight: FontWeight.w600)),
          const SizedBox(width: 12),
          if (sites.isNotEmpty)
            MenuField(
              compact: true,
              entries: [
                for (final s in sites)
                  MenuEntry(
                    s.id,
                    checked: s.id == site?.id,
                    onPick: () => onSite(s.id),
                  ),
                if (sites.length > 1) ...[
                  MenuEntry.divider,
                  MenuEntry(
                    'All sites',
                    checked: site == null,
                    onPick: () => onSite(null),
                  ),
                ],
              ],
              label: Text(site?.id ?? 'All sites'),
            ),
        ],
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          if (fresh?.lineText(
                context,
                // Narrow, the site's menu keeps its room, as GitHub's bar.
                short: MediaQuery.sizeOf(context).width < 1000,
                still: lineStill,
              )
              case final line?)
            Padding(padding: const EdgeInsets.only(right: 8), child: line),
          IconTap(
            Icons.refresh,
            tooltip: withKey('Refresh', cmdLabel(LogicalKeyboardKey.keyR)),
            onTap: onRefresh,
          ),
          IconTap(
            Icons.close,
            tooltip: withKey('Close', 'Esc'),
            onTap: onClose,
          ),
        ],
      ),
    );
  }
}

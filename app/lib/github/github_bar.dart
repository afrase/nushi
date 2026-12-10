import 'package:flutter/services.dart';
import 'package:nushi/controls/freshness.dart';
import 'package:nushi/controls/menu.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/github/github_filters.dart';
import 'package:nushi/keys/keys.dart';
import 'package:nushi/settings/settings.dart';
import 'package:nushi/text/text_width.dart';
import 'package:nushi/theme/theme.dart';
import 'package:nushi/window/panes.dart';

/// Review requested's choice: "Only me" (pull requests asking me by
/// name) or "Me and my teams" (a team of mine asked too).
class Whose extends StatelessWidget {
  const new({required this.onPick, super.key});

  final ValueChanged<bool> onPick;

  @override
  Widget build(BuildContext context) {
    final teams = githubTeamReviews.value;
    return MenuField(
      compact: true,
      entries: [
        MenuEntry('Only me', checked: !teams, onPick: () => onPick(false)),
        MenuEntry(
          'Me and my teams',
          checked: teams,
          onPick: () => onPick(true),
        ),
      ],
      label: Text(teams ? 'Me and my teams' : 'Only me'),
    );
  }
}

/// The view's bar: the host shown (a menu of the others), which
/// repositories (all, the known folders', some owners'; those hidden),
/// the span of time, Refresh, Close.
class GitHubBar extends StatelessWidget {
  const new({
    required this.hosts,
    required this.host,
    required this.known,
    required this.knownRepos,
    required this.owners,
    required this.hidden,
    required this.seen,
    required this.onOwners,
    required this.onHidden,
    required this.onDays,
    required this.fresh,
    required this.onHost,
    required this.onKnown,
    required this.onRefresh,
    required this.onClose,
    this.lineStill = false,
    super.key,
  });

  final List<GitHubHost> hosts;
  final GitHubHost? host;
  final bool known;
  final int knownRepos;
  final List<String> owners;
  final List<String> hidden;
  final List<String> seen;
  final ValueChanged<List<String>> onOwners;
  final ValueChanged<List<String>> onHidden;
  final ValueChanged<int> onDays;

  /// How fresh the inbox is, left of Refresh; null while a page shows,
  /// which says its own.
  final Freshness? fresh;

  /// Whether the line's words stand still: a first load, whose skeleton
  /// is the wait's one moving cue (past `Waits.loading`; nothing moves
  /// before).
  final bool lineStill;
  final ValueChanged<String> onHost;
  final ValueChanged<bool> onKnown;

  /// Refresh: the line (the inbox's, or the open page's) says it's asked,
  /// so the button doesn't wait on it as well (ADR 0153).
  final VoidCallback onRefresh;
  final VoidCallback onClose;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final h = host;
    return PaneHeader(
      plain: true,
      inset: 20,
      end: 8,
      lead: Row(
        children: [
          Text('GitHub', style: theme.ui(t.text, weight: FontWeight.w600)),
          // The filters in a row of their own: a Flexible beside a Spacer would
          // take half the free width, leaving the buttons mid-bar.
          Expanded(
            child: Row(
              children: [
                const SizedBox(width: 12),
                if (hosts.length > 1)
                  MenuField(
                    compact: true,
                    entries: [
                      for (final x in hosts)
                        MenuEntry(
                          x.host,
                          detail: x.login,
                          checked: x.host == h?.host,
                          onPick: () => onHost(x.host),
                        ),
                    ],
                    label: Text(h?.host ?? ''),
                  )
                else if (h != null)
                  Flexible(child: _Account(h)),
                const SizedBox(width: 12),
                if (h != null) ...[
                  Flexible(
                    child: ReposMenu(
                      known: known,
                      knownRepos: knownRepos,
                      owners: owners,
                      hidden: hidden,
                      seen: seen,
                      onKnown: onKnown,
                      onOwners: onOwners,
                      onHidden: onHidden,
                    ),
                  ),
                  const SizedBox(width: 12),
                  ValueListenableBuilder(
                    valueListenable: githubDays,
                    builder: (context, days, _) =>
                        UpdatedMenu(days: days, onPick: onDays),
                  ),
                ],
              ],
            ),
          ),
        ],
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          if (fresh?.lineText(
                context,
                // Narrow, the filters keep their room.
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

/// Who on which host, in the bar: "mona on github.com" ("github.com, mona"
/// read as two things). Where both don't fit, " on github.com" is what
/// gives way, dropped whole and said on hover, so the login shows whole
/// (issue 119); only a login too long for the room alone is cut.
class _Account extends StatelessWidget {
  const new(this.host);

  final GitHubHost host;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final style = theme.ui(theme.t.textSecondary, size: 12);
    final h = host;
    final both = h.login.isEmpty ? h.host : '${h.login} on ${h.host}';
    return LayoutBuilder(
      builder: (context, box) {
        final fits = textWidth(context, both, style) <= box.maxWidth;
        final text = Text(
          fits || h.login.isEmpty ? both : h.login,
          maxLines: 1,
          overflow: TextOverflow.ellipsis,
          style: style,
        );
        return fits || h.login.isEmpty ? text : tooltip(context, both, text);
      },
    );
  }
}

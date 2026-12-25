import 'package:nushi/agents/agents.dart';
import 'package:nushi/agents/trust_ask.dart';
import 'package:nushi/chats/chat_paths.dart';
import 'package:nushi/controls/folder_button.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/motion/slides.dart';
import 'package:nushi/theme/theme.dart';

export 'package:nushi/agents/trust_ask.dart';

/// [file], one of [ask]'s, as the card shows it: from the folder when it's
/// in it, else with the home folder as "~".
String trustFileShown(TrustAsk ask, String file) =>
    insideOf(ask.folder, file) ?? tildePath(file);

/// What the card says of an agent that uses a project's servers only once
/// they are allowed ([TrustAsk.holdsBack]).
String heldBackWords(TrustAsk ask) => ask.shownAs == null
    ? '${agentTitle(ask.agent)} uses these only once you allow it. Then the '
          'model can call them without asking, and a program runs as you. '
          'Review them first.'
    : 'You allowed the same servers for this repository, but the files they '
          'run come from the pull request. Review it before you start.';

/// What a folder would have the agent run on its own, before a chat starts
/// or moves there: each file and what it runs, exactly, with "Start
/// anyway" and Cancel. A warning, not a rule (ADR 0023).
class TrustCard extends StatelessWidget {
  const new(this.ask, {super.key});

  final TrustAsk ask;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final byFile = <String, List<FolderRun>>{};
    for (final r in ask.runs) {
      (byFile[r.file] ??= []).add(r);
    }
    final agent = agentTitle(ask.agent);
    final brings = ask.holdsBack
        ? 'has MCP servers of its own'
        : 'includes commands that run automatically';
    return Center(
      child: ConstrainedBox(
        constraints: const BoxConstraints(maxWidth: 680),
        child: SingleChildScrollView(
          padding: const EdgeInsets.all(24),
          child: Container(
            padding: const EdgeInsets.all(16),
            decoration: cardBox(t),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              spacing: 10,
              children: [
                Row(
                  spacing: 8,
                  children: [
                    Icon(Icons.warning_amber_rounded, size: 16, color: t.needs),
                    Flexible(
                      child: Text(
                        '${ask.shownAs ?? folderParts(ask.folder).$1} $brings',
                        style: theme.ui(t.text, weight: FontWeight.w600),
                      ),
                    ),
                  ],
                ),
                Text(
                  ask.holdsBack
                      ? heldBackWords(ask)
                      : ask.shownAs == null
                      ? '$agent doesn’t trust ${tildePath(ask.folder)} yet. '
                            'When a chat starts there, $agent runs these '
                            'commands without asking. Review them before you '
                            'start.'
                      : 'When a chat starts on this pull request’s head '
                            'commit, $agent runs these commands without '
                            'asking. Review them before you start.',
                  style: theme.ui(t.textSecondary, size: 12),
                ),
                for (final MapEntry(key: file, value: runs) in byFile.entries)
                  Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    spacing: 4,
                    children: [
                      Text(
                        trustFileShown(ask, file),
                        style: theme.code(t.textMuted, size: 11.5),
                      ),
                      for (final r in runs)
                        Padding(
                          padding: const EdgeInsets.only(left: 12),
                          child: r.command.contains('\n')
                              ? _Block(r)
                              : SelectableText.rich(
                                  TextSpan(
                                    children: [
                                      TextSpan(
                                        text: '${r.what}  ',
                                        style: theme.ui(t.text, size: 12),
                                      ),
                                      TextSpan(
                                        text: r.command,
                                        style: theme.code(t.text, size: 12),
                                      ),
                                    ],
                                  ),
                                ),
                        ),
                    ],
                  ),
                Row(
                  mainAxisAlignment: MainAxisAlignment.end,
                  spacing: 8,
                  children: [
                    Button(
                      label: 'Cancel',
                      onPressed: () => ask.decide(start: false),
                    ),
                    if (ask.canLeaveOut)
                      Button(
                        label: ask.goOnWithout,
                        onPressed: () => ask.decide(start: true, without: true),
                      ),
                    Button(
                      label: ask.goOn,
                      kind: ButtonKind.primary,
                      onPressed: () => ask.decide(start: true),
                    ),
                  ],
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}

/// A run whose text has many lines (a file shown whole), in a box of its
/// own that scrolls.
class _Block extends StatelessWidget {
  const new(this.run);

  final FolderRun run;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      spacing: 4,
      children: [
        Text(run.what, style: theme.ui(t.text, size: 12)),
        Container(
          constraints: const BoxConstraints(maxHeight: 240),
          width: double.infinity,
          clipBehavior: Clip.antiAlias,
          decoration: BoxDecoration(
            color: t.codeBlock,
            borderRadius: BorderRadius.circular(NushiTheme.control),
          ),
          child: SingleChildScrollView(
            padding: const EdgeInsets.all(10),
            child: SelectableText(
              run.command,
              style: theme.code(t.text, size: 12),
            ),
          ),
        ),
      ],
    );
  }
}

/// Over the app, once, what didn't happen ([Daemon.notice]): a start the
/// user walked away from. Dismissed with ×.
class NoticeBar extends StatelessWidget {
  const new(this.daemon, {super.key});

  final Daemon daemon;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    return TopBar(
      child: Row(
        spacing: 10,
        children: [
          Icon(Icons.shield_outlined, size: 14, color: t.textMuted),
          Expanded(
            child: Text(
              daemon.notice ?? '',
              style: theme.ui(t.textSecondary, size: 12),
            ),
          ),
          IconTap(
            Icons.close,
            size: 13,
            tooltip: 'Dismiss',
            onTap: daemon.dismissNotice,
          ),
        ],
      ),
    );
  }
}

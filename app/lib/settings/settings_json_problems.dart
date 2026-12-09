import 'package:nushi/controls/controls.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart' show SettingsProblem;
import 'package:nushi/theme/theme.dart';

/// How a problem of the settings file reads: its icon, its word and its
/// ink. An error and a warning differ by icon and word, never by colour
/// alone; a key Nushi doesn't know is a faded hint, as VS Code fades
/// "Unknown Configuration Setting".
typedef ProblemLook = ({IconData icon, String word, Color ink});

/// [p]'s look: a syntax error or a file that can't be read is an Error
/// (nothing of the file is used); a value its setting can't take and a
/// trailing comma are Warnings, as VS Code marks both (the default is
/// used, or it's read anyway); a key Nushi doesn't know is a Hint.
ProblemLook problemLook(Tokens t, SettingsProblem p) => switch (p.kind) {
  'syntax' ||
  'unreadable' => (icon: Icons.error_outline, word: 'Error', ink: t.crashed),
  'unknown' => (icon: Icons.info_outline, word: 'Hint', ink: t.textMuted),
  _ => (icon: Icons.warning_amber_rounded, word: 'Warning', ink: t.needs),
};

/// The settings file's problems under its editor (ADR 0166; VS Code puts
/// squiggles in the text, which sumi doesn't draw yet): each its icon,
/// its word, its line and why, a click going to the line. They are the
/// file's as saved: while the editor has unsaved edits the title says
/// so, since lines may have moved. [onLine] takes a line from 1.
class SettingsJsonProblems extends StatelessWidget {
  const new({
    required this.problems,
    required this.onLine,
    super.key,
    this.asSaved = false,
  });

  final List<SettingsProblem> problems;
  final void Function(int line) onLine;

  /// Whether the editor's text differs from the file they are of.
  final bool asSaved;

  /// The most rows shown before the list scrolls.
  static const shownRows = 4;

  /// A row's height at least: one line of why.
  static const rowHeight = 30.0;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final count = problems.length;
    final title = Row(
      spacing: 8,
      children: [
        Text(
          'Problems',
          style: theme.ui(t.textSecondary, size: 12, weight: FontWeight.w600),
        ),
        Text(
          count == 0 ? 'None' : '$count',
          style: theme.ui(t.textMuted, size: 12),
        ),
        if (asSaved && count > 0)
          Flexible(
            child: Text(
              'in the saved file',
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: theme.ui(t.textMuted, size: 12),
            ),
          ),
      ],
    );
    return Column(
      key: const ValueKey('settings-json-problems'),
      crossAxisAlignment: CrossAxisAlignment.stretch,
      mainAxisSize: MainAxisSize.min,
      children: [
        Padding(padding: const EdgeInsets.fromLTRB(2, 10, 2, 4), child: title),
        if (count > 0)
          ConstrainedBox(
            constraints: const BoxConstraints(
              maxHeight: rowHeight * shownRows + rowHeight / 2,
            ),
            child: ListView(
              shrinkWrap: true,
              padding: EdgeInsets.zero,
              children: [for (final p in problems) _row(context, theme, t, p)],
            ),
          ),
      ],
    );
  }

  Widget _row(
    BuildContext context,
    NushiTheme theme,
    Tokens t,
    SettingsProblem p,
  ) {
    final look = problemLook(t, p);
    final faded = p.kind == 'unknown';
    final line = Row(
      spacing: 8,
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Icon(look.icon, size: 15, color: look.ink),
        SizedBox(
          width: 58,
          child: Text(
            look.word,
            style: theme.ui(look.ink, size: 12, weight: FontWeight.w600),
          ),
        ),
        if (p.line > 0)
          SizedBox(
            width: 54,
            child: Text(
              'Line ${p.line}',
              style: theme.ui(t.textSecondary, size: 12),
            ),
          ),
        Expanded(
          // Whole, on more lines where it must: nothing of why is cut.
          child: Text(
            p.reason,
            style: theme.ui(faded ? t.textMuted : t.text, size: 12),
          ),
        ),
      ],
    );
    final row = ConstrainedBox(
      constraints: const BoxConstraints(minHeight: rowHeight),
      child: Padding(
        padding: const EdgeInsets.symmetric(horizontal: 6, vertical: 7),
        child: line,
      ),
    );
    if (p.line <= 0) return row;
    return Tap(
      key: ValueKey('settings-problem ${p.line} ${p.key}'),
      tooltip: 'Go to line ${p.line}',
      onTap: () => onLine(p.line),
      child: row,
    );
  }
}

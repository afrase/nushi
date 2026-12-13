import 'package:nushi/assistant/dream_words.dart';
import 'package:nushi/assistant/dreams.dart';
import 'package:nushi/controls/skeleton.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/motion/motion.dart';
import 'package:nushi/theme/theme.dart';

// The parts of the Memory page's last dream card (`dream_card.dart`)
// that show what a run did: its lines, its report, the dreams before it,
// and their shapes while they come.

/// The most lines of one file the card shows; the rest are counted.
const _fileLines = 10;

/// The most earlier dreams listed; the rest are counted.
const _earlier = 6;

/// Each line the run added (a plus) or removed (struck), under its file's
/// name; all struck once the run is undone.
class DreamLines extends StatelessWidget {
  const new(this.run, {super.key});

  final DreamRow run;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final undone = run.undone != null;
    Widget line(String text, {required bool added}) => Padding(
      padding: const EdgeInsets.symmetric(vertical: 3),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Padding(
            padding: const EdgeInsets.only(top: 2),
            child: Icon(
              added ? Icons.add : Icons.remove,
              size: 14,
              color: undone ? t.textMuted : (added ? t.done : t.crashed),
            ),
          ),
          const SizedBox(width: 8),
          Expanded(
            child: Text(
              text,
              style: theme
                  .ui(added && !undone ? t.text : t.textSecondary)
                  .copyWith(
                    decoration: added && !undone
                        ? null
                        : TextDecoration.lineThrough,
                    decorationColor: t.textMuted,
                  ),
            ),
          ),
        ],
      ),
    );
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        for (final f in run.files) ...[
          Padding(
            padding: const EdgeInsets.only(top: 4, bottom: 2),
            child: Text(f.path, style: theme.ui(t.textMuted, size: 12)),
          ),
          for (final l in f.added.take(_fileLines)) line(l, added: true),
          for (final l in f.removed.take(
            (_fileLines - f.added.length).clamp(0, _fileLines),
          ))
            line(l, added: false),
          if (_left(f) > 0)
            Padding(
              padding: const EdgeInsets.only(left: 22, top: 2),
              child: Text(
                '${counted(_left(f))} more',
                style: theme.ui(t.textMuted, size: 12),
              ),
            ),
        ],
        const SizedBox(height: 4),
      ],
    );
  }

  /// [f]'s lines not shown: past the card's few, and those the daemon
  /// left out.
  int _left(DreamFileRow f) =>
      (f.added.length + f.removed.length - _fileLines).clamp(0, 1 << 30) +
      f.more;

  static String counted(int n) => n == 1 ? '1 line' : '$n lines';
}

/// The run's report, folded under its name; the fold's words stay as it
/// opens, only its chevron turns.
class DreamReport extends StatefulWidget {
  const new(this.report, {super.key});

  final String report;

  @override
  State<DreamReport> createState() => _DreamReportState();
}

class _DreamReportState extends State<DreamReport> {
  bool _open = false;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    return Padding(
      padding: const EdgeInsets.only(top: 10),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Tap(
            onTap: () => setState(() => _open = !_open),
            padding: const EdgeInsets.symmetric(horizontal: 4, vertical: 3),
            child: Row(
              mainAxisSize: MainAxisSize.min,
              children: [
                AnimatedRotation(
                  turns: _open ? 0.25 : 0,
                  duration: Motion.quick,
                  child: Icon(
                    Icons.chevron_right,
                    size: 16,
                    color: t.textMuted,
                  ),
                ),
                const SizedBox(width: 4),
                Text("The dream's report", style: theme.ui(t.textSecondary)),
              ],
            ),
          ),
          if (_open)
            Padding(
              padding: const EdgeInsets.fromLTRB(24, 4, 0, 0),
              child: Text(widget.report, style: theme.ui(t.textSecondary)),
            ),
        ],
      ),
    );
  }
}

/// The dreams before the last: each its date, time and count line.
class EarlierDreams extends StatelessWidget {
  const new(this.runs, {super.key});

  final List<DreamRow> runs;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final style = theme.ui(t.textSecondary);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Padding(
          padding: const EdgeInsets.symmetric(vertical: 14),
          child: Divider(height: 1, thickness: 1, color: t.line),
        ),
        Text(
          'Earlier dreams',
          style: theme.ui(t.text, weight: FontWeight.w500),
        ),
        const SizedBox(height: 6),
        for (final d in runs.take(_earlier))
          Padding(
            padding: const EdgeInsets.symmetric(vertical: 2),
            child: Text(
              [
                dreamWhen(d),
                dreamCounts(d),
                if (d.undone != null) 'undone',
              ].where((s) => s.isNotEmpty).join(', '),
              style: style,
            ),
          ),
        if (runs.length > _earlier)
          Padding(
            padding: const EdgeInsets.only(top: 2),
            child: Text(
              '${runs.length - _earlier} more before',
              style: theme.ui(t.textMuted, size: 12),
            ),
          ),
      ],
    );
  }
}

/// Three lines' shapes in the run's lines' place while the dream runs.
class DreamLinesLoading extends StatelessWidget {
  const new({super.key});

  @override
  Widget build(BuildContext context) => const Shimmer(
    child: Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      spacing: 9,
      children: [
        Skeleton.line(widthFactor: 0.2, size: 12),
        Skeleton.line(widthFactor: 0.6),
        Skeleton.line(widthFactor: 0.5),
      ],
    ),
  );
}

/// The card's shape while the dreams are listed.
class DreamCardLoading extends StatelessWidget {
  const new({super.key});

  @override
  Widget build(BuildContext context) => const Shimmer(
    child: Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      spacing: 10,
      children: [
        Skeleton.line(width: 120, size: 14),
        Skeleton.line(widthFactor: 0.7),
        Skeleton.line(widthFactor: 0.55),
        Skeleton.line(widthFactor: 0.6),
        Row(
          spacing: 8,
          children: [
            Skeleton.block(width: 140, height: 28, radius: NushiTheme.control),
            Skeleton.block(width: 96, height: 28, radius: NushiTheme.control),
          ],
        ),
      ],
    ),
  );
}

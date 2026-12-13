import 'package:connectrpc/connect.dart' show ConnectException;
import 'package:nushi/assistant/assistant.dart';
import 'package:nushi/assistant/schedule_words.dart';
import 'package:nushi/controls/controls.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/theme/theme.dart';

/// Why Stop is off while a prompt run waits behind another turn.
const queuedWhy = 'Waits for the current turn';

/// Why Stop is off while nothing of the schedule runs.
const idleWhy = 'Nothing runs now.';

/// The sheet's Last run line with Stop at its end (spec 10.4, ADR 0168):
/// Stop stops the run going now, the dream's or a prompt run whose turn
/// has started (the daemon's StopScheduleRun), with its spinner on
/// itself and its label kept. It stays in its place whatever runs, off
/// saying why: nothing runs, or the run waits behind the current turn,
/// which the line under it says too. A stop the daemon refused (the run
/// ended a moment before) shows its words under it until the next run.
class LastRunLine extends StatefulWidget {
  const new({required this.daemon, required this.row, super.key});

  final Daemon daemon;
  final ScheduleRow row;

  @override
  State<LastRunLine> createState() => _LastRunLineState();
}

class _LastRunLineState extends State<LastRunLine> {
  /// Why the last Stop was refused, for the run [_refusedFor].
  var _refused = '';
  String? _refusedFor;

  @override
  void didUpdateWidget(LastRunLine old) {
    super.didUpdateWidget(old);
    // Another run going lets the refusal go for good, so its end
    // doesn't bring it back.
    final run = widget.row.running?.id;
    if (run != null && run != _refusedFor) {
      _refused = '';
      _refusedFor = null;
    }
  }

  Future<void> _stop() async {
    final run = widget.row.running?.id;
    setState(() => _refused = '');
    try {
      await widget.daemon.stopScheduleRun(widget.row.file);
    } on ConnectException catch (e) {
      if (!mounted) return;
      setState(() {
        _refused = e.message;
        _refusedFor = run;
      });
    }
  }

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final running = widget.row.running;
    final queued = running != null && running.started == null;
    final why = switch (running) {
      null => idleWhy,
      _ when queued => queuedWhy,
      _ => '',
    };
    final said = lastRunWords(widget.row);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      spacing: 4,
      children: [
        Row(
          children: [
            SizedBox(
              width: 72,
              child: Text('Last run', style: theme.ui(t.textMuted)),
            ),
            Expanded(
              child: Text(said.words, style: theme.ui(said.tone.ink(t))),
            ),
            const SizedBox(width: 8),
            Button(
              label: 'Stop',
              runningLabel: 'Stop',
              kind: ButtonKind.destructive,
              tooltip: why,
              onPressed: why.isEmpty ? _stop : null,
            ),
          ],
        ),
        if (queued)
          Padding(
            padding: const EdgeInsets.only(left: 72),
            child: Text(queuedWhy, style: theme.ui(t.textMuted, size: 12)),
          ),
        if (_refused.isNotEmpty)
          Padding(
            padding: const EdgeInsets.only(left: 72),
            child: Text(_refused, style: theme.ui(t.crashed, size: 12)),
          ),
      ],
    );
  }
}

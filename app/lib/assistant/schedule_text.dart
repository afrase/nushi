import 'package:flutter/foundation.dart' show immutable;

// A schedule file's text as the schedule sheet reads it (ADR 0168): its
// task, which the daemon's row leaves out, and for a file that doesn't
// read, the header lines it holds, so the sheet can mend it. The daemon's
// own reading is internal/schedulefile's Parse; where the task begins is
// the same rule here (tools/twins' schedule-task).

/// What a schedule file says, read leniently: each known header line
/// as written, the first of each kept, and the text after the dash line.
@immutable
final class ScheduleText {
  const new({
    this.name = '',
    this.when = '',
    this.on = false,
    this.late = false,
    this.onceADay = false,
    this.task = '',
  });

  /// [text] read as the daemon's Parse walks it: a byte order mark
  /// dropped, blank lines skipped, an opening `---` before the first
  /// header line taken as a front matter's, and the next `---` line
  /// ending the header. A line that isn't a known `key: value` is passed
  /// over, where Parse would refuse the file. With no dash line there is
  /// no task.
  factory of(String text) {
    final body = text.startsWith(_bom) ? text.substring(1) : text;
    final lines = body.split('\n');
    final said = <String, String>{};
    var started = false;
    for (final (i, raw) in lines.indexed) {
      final line = raw.trim();
      if (line == '---' && !started) {
        started = true;
        continue;
      }
      if (line == '---') {
        return ScheduleText._from(
          said,
          task: _cleanTask(lines.skip(i + 1).join('\n')),
        );
      }
      if (line.isEmpty) continue;
      started = true;
      final colon = line.indexOf(':');
      if (colon < 0) continue;
      final key = line.substring(0, colon).trim().toLowerCase();
      said.putIfAbsent(key, () => line.substring(colon + 1).trim());
    }
    return ScheduleText._from(said);
  }

  /// The header [said] holds, with [task].
  factory _from(Map<String, String> said, {String task = ''}) => ScheduleText(
    name: said['name'] ?? '',
    when: said['when'] ?? '',
    on: said['on'] == 'true',
    late: said['late'] == 'run',
    onceADay: said['once a day'] == 'true',
    task: task,
  );

  final String name;

  /// Its when as written ("weekdays 08:00").
  final String when;
  final bool on;

  /// Its `late: run` line.
  final bool late;

  /// Its `once a day: true` line.
  final bool onceADay;

  /// The text sent at each run: what follows the dash line, its blank
  /// lines at the start and its blank ends trimmed, as the daemon keeps
  /// it.
  final String task;
}

/// A byte order mark, which a file may start with.
const _bom = '\u{feff}';

/// [s] as the daemon's cleanTask leaves it: spaces and line breaks off
/// its end, then whole blank lines off its start (a first line's own
/// indent kept).
String _cleanTask(String s) {
  var rest = s.replaceFirst(RegExp(r'[ \t\r\n]+$'), '');
  while (true) {
    final nl = rest.indexOf('\n');
    if (nl < 0 || rest.substring(0, nl).trim().isNotEmpty) return rest;
    rest = rest.substring(nl + 1);
  }
}

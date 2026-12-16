import 'dart:convert';

import 'package:connectrpc/connect.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';

import '../fake_daemon.dart';

// The schedule sheet's side of FakeDaemon (U3, ADR 0168): the schedule
// files GetFile reads, the daemon's reading of a when for SaveSchedule's
// check, and a save written back to its file.

/// The when forms the fake reads, and their words, as the daemon says
/// them (internal/schedulefile's Words); any other when doesn't read.
const _whenWords = {
  'daily 03:00': 'Daily at 03:00',
  'daily 05:00': 'Daily at 05:00',
  'daily 06:30': 'Daily at 06:30',
  'daily 11:00': 'Daily at 11:00',
  'fri 16:00': 'Fridays at 16:00',
  'weekdays 07:45': 'Weekdays at 07:45',
  'weekdays sometime 08:00-10:00': 'Weekdays, sometime 08:00 to 10:00',
  'daily every 3h 06:00-21:00': 'Daily, every 3 hours from 06:00 to 21:00',
  'once 2026-10-29 07:00': 'Once, 29 October 2026 at 07:00',
};

/// What the fake says of a when it can't read, as the daemon's ParseWhen.
String whenProblem(String when) {
  final last = when.trim().split(' ').last;
  return "'$last' is not a time like 05:00.";
}

/// The task each schedule of `schedulesInEveryState` is given in its
/// file (invented).
const sheetTasks = {
  'dream.md': 'Never merge or drop lines about the greenhouse plan.',
  'friday-wrap-up.md': 'Sum up the week in five lines.',
  'garden-log.md': 'Add one line on what grew today.',
  'morning-prep.md':
      'Look over today and say what needs me.\nStay quiet when nothing does.',
  'rain-check.md': 'Check the rain gauge log for anything odd.',
  'seed-order.md': 'Remind me the seed order goes out today.',
  'shed-key.md': 'Ask Dana whether the shed key is back.',
};

/// The schedule sheet's fake: GetFile reads each schedule's file, the
/// check reads a when, and a save writes its file.
extension SheetFakes on FakeDaemon {
  /// Writes each of [schedules] as its file under `schedules/`, with its
  /// task from [sheetTasks]; a file whose row has a problem gets the
  /// when the problem names (`daily 5am`).
  void scheduleFiles() {
    for (final s in schedules) {
      final when = s.problem.isNotEmpty ? 'daily 5am' : s.when;
      writeSchedule(
        s.file,
        name: s.name,
        when: when,
        on: s.on,
        late: s.late,
        onceADay: s.onceADay,
        task: sheetTasks[s.file] ?? '',
      );
    }
  }

  /// Writes `schedules/[file]` as the daemon would.
  void writeSchedule(
    String file, {
    required String name,
    required String when,
    required bool on,
    bool late = false,
    bool onceADay = false,
    String task = '',
  }) {
    final head = StringBuffer()
      ..writeln('name: $name')
      ..writeln('when: $when')
      ..writeln('on: $on');
    if (late) head.writeln('late: run');
    if (onceADay) head.writeln('once a day: true');
    head.writeln('---');
    if (task.trim().isNotEmpty) head.writeln(task.trim());
    files['schedules/$file'] = utf8.encode(head.toString());
  }

  /// Answers SaveSchedule's check from [_whenWords], and writes a save's
  /// file before the fake's own answer takes it, unless [refuse] says
  /// why the daemon refuses it.
  void readsWhens({String? refuse}) => on((input) {
    if (input is! SaveScheduleRequest) return null;
    final words = _whenWords[input.when];
    if (input.checkOnly) {
      beta2Calls.add(input);
      final row = schedules.firstWhere((s) => s.file == input.file);
      return SaveScheduleResponse(
        schedule: Schedule(
          file: input.file,
          name: input.name,
          when: input.when,
          dream: row.dream,
          words: words ?? '',
          problem: words == null ? whenProblem(input.when) : '',
        ),
      );
    }
    if (refuse != null) {
      beta2Calls.add(input);
      throw ConnectException(Code.failedPrecondition, refuse);
    }
    writeSchedule(
      input.file,
      name: input.name,
      when: input.when,
      on: input.on,
      late: input.late,
      onceADay: input.onceADay,
      task: input.task,
    );
    for (final s in schedules.where((s) => s.file == input.file)) {
      s
        ..words = words ?? s.words
        ..problem = '';
    }
    return null;
  });

  /// The beta 2 calls of kind [T], in order.
  List<T> asked<T>() => beta2Calls.whereType<T>().toList();
}

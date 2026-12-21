import 'package:flutter/foundation.dart' show immutable;

import 'package:nushi/gen/nushi/v1/nushi.pb.dart';

/// The assistant as the daemon last said (ADR 0168): on or off, its one
/// chat, agent and home, why the last Turn on failed, its offers' switch,
/// and Nushi's own instructions and dream steps for it.
/// `Daemon.assistant` holds it; null there before a daemon with the
/// assistant's calls has said, or for one without them.
@immutable
final class AssistantState {
  const new({
    this.on = false,
    this.chatId = '',
    this.agent = '',
    this.home = '',
    this.problem = '',
    this.offersOff = false,
    this.offersProblem = '',
    this.agentNext = '',
    this.agentNextSideChat = false,
    this.agentProblem = '',
    this.instructions = '',
    this.dreamSteps = '',
  });

  /// [a] as the daemon sends it; [instructions] and [dreamSteps] are
  /// GetAssistant's own, which its event leaves out.
  factory of(Assistant a, {String instructions = '', String dreamSteps = ''}) =>
      AssistantState(
        on: a.on,
        chatId: a.chatId,
        agent: a.agent,
        home: a.home,
        problem: a.problem,
        offersOff: a.offersOff,
        offersProblem: a.offersProblem,
        agentNext: a.agentNext,
        agentNextSideChat: a.agentNextSideChat,
        agentProblem: a.agentProblem,
        instructions: instructions,
        dreamSteps: dreamSteps,
      );

  final bool on;

  /// Its one chat's id; empty before it was first turned on.
  final String chatId;

  /// The agent kind it runs on ("claude").
  final String agent;

  /// Its home folder, its chat's folder.
  final String home;

  /// Why the last Turn on failed, in plain words; empty when it didn't.
  final String problem;

  /// The home's `options.json` says `"offers": false`, as it last read
  /// well: replies end without offers (API 171; false from an older
  /// daemon).
  final bool offersOff;

  /// Why `options.json` doesn't read now, in words; empty when it reads.
  /// [offersOff] keeps its last good value meanwhile.
  final String offersProblem;

  /// The agent its chat switches to once it is free (a turn ends, a side
  /// chat closes): `settings.json`'s `assistant.agent`, or a switch picked
  /// while it worked; empty for none (and from a daemon below API 179).
  final String agentNext;

  /// [agentNext] waits on an open side chat, which only closing it frees
  /// (API 181; false from an older daemon, and while a turn, a queued
  /// message or the dream holds it).
  final bool agentNextSideChat;

  /// Why the switch `settings.json`'s `assistant.agent` asked for didn't
  /// happen, in words; empty once it does or the file names [agent] (and
  /// from a daemon below API 179).
  final String agentProblem;

  /// Nushi's part of the home's AGENTS.md, which Settings shows read only.
  final String instructions;

  /// The dream's built-in steps, which the dream's sheet shows read only;
  /// empty from a daemon that doesn't say (below API 171).
  final String dreamSteps;

  @override
  bool operator ==(Object other) =>
      other is AssistantState &&
      other.on == on &&
      other.chatId == chatId &&
      other.agent == agent &&
      other.home == home &&
      other.problem == problem &&
      other.offersOff == offersOff &&
      other.offersProblem == offersProblem &&
      other.agentNext == agentNext &&
      other.agentNextSideChat == agentNextSideChat &&
      other.agentProblem == agentProblem &&
      other.instructions == instructions &&
      other.dreamSteps == dreamSteps;

  @override
  int get hashCode => Object.hash(
    on,
    chatId,
    agent,
    home,
    problem,
    offersOff,
    offersProblem,
    agentNext,
    agentNextSideChat,
    agentProblem,
    instructions,
    dreamSteps,
  );
}

/// How a schedule's run ended, as the daemon says it (`ScheduleRun.outcome`).
enum ScheduleOutcome {
  /// It hasn't ended: it runs, or waits its turn.
  running(''),
  done('done'),

  /// It answered only `<nushi-quiet/>`: nothing to say.
  quiet('quiet'),
  missed('missed'),
  skipped('skipped'),
  refused('refused'),

  /// It waits on the user: a permission or a question.
  waiting('waiting'),
  stalled('stalled'),
  interrupted('interrupted'),
  failed('failed'),

  /// A dream that found nothing to dream.
  nothing('nothing'),

  /// A word this app doesn't know, from a newer daemon.
  other('?');

  new(this.word);

  /// The daemon's word for it.
  final String word;

  /// The outcome the daemon's [word] names.
  static ScheduleOutcome of(String word) => values.firstWhere(
    (o) => o.word == word,
    orElse: () => ScheduleOutcome.other,
  );
}

/// One run of a schedule (the daemon's `ScheduleRun`).
@immutable
final class ScheduleRunRow {
  const new({
    required this.id,
    required this.file,
    required this.name,
    this.due,
    this.started,
    this.ended,
    this.outcome = ScheduleOutcome.running,
    this.note = '',
    this.report = '',
  });

  /// [r] as the daemon sends it.
  factory of(ScheduleRun r) => ScheduleRunRow(
    id: r.id,
    file: r.file,
    name: r.name,
    due: _time(r.due.toInt()),
    started: _time(r.started.toInt()),
    ended: _time(r.ended.toInt()),
    outcome: ScheduleOutcome.of(r.outcome),
    note: r.note,
    report: r.report,
  );

  final String id;

  /// Its schedule's file name, and the schedule's name as the run began.
  final String file;
  final String name;

  /// The slot it was for, when its turn started (null while queued, or
  /// never started), and when it ended (null while it runs).
  final DateTime? due;
  final DateTime? started;
  final DateTime? ended;
  final ScheduleOutcome outcome;

  /// The reason for its outcome, or the agent's error.
  final String note;

  /// A dream's last reply.
  final String report;

  @override
  bool operator ==(Object other) =>
      other is ScheduleRunRow &&
      other.id == id &&
      other.file == file &&
      other.name == name &&
      other.due == due &&
      other.started == started &&
      other.ended == ended &&
      other.outcome == outcome &&
      other.note == note &&
      other.report == report;

  @override
  int get hashCode =>
      Object.hash(id, file, name, due, started, ended, outcome, note, report);
}

/// One file of the assistant's `schedules/` folder (the daemon's
/// `Schedule`), as the Schedules page and Today's Coming up show it.
@immutable
final class ScheduleRow {
  const new({
    required this.file,
    this.name = '',
    this.when = '',
    this.words = '',
    this.on = false,
    this.dream = false,
    this.late = false,
    this.onceADay = false,
    this.problem = '',
    this.added,
    this.next,
    this.nextEnd,
    this.last,
    this.running,
  });

  /// [s] as the daemon sends it.
  factory of(Schedule s) => ScheduleRow(
    file: s.file,
    name: s.name,
    when: s.when,
    words: s.words,
    on: s.on,
    dream: s.dream,
    late: s.late,
    onceADay: s.onceADay,
    problem: s.problem,
    added: _time(s.added.toInt()),
    next: _time(s.next.toInt()),
    nextEnd: _time(s.nextEnd.toInt()),
    last: s.hasLast() ? ScheduleRunRow.of(s.last) : null,
    running: s.hasRunning() ? ScheduleRunRow.of(s.running) : null,
  );

  /// Its file name in `schedules/`, and its id ("morning-prep.md").
  final String file;
  final String name;

  /// Its when as written, and the same in words.
  final String when;
  final String words;
  final bool on;

  /// It is the dream (`dream.md`).
  final bool dream;

  /// A slot that couldn't run on time runs once at the first chance
  /// after it: its file's `late: run` line (the dream runs late anyway).
  final bool late;

  /// A slot is skipped when it already ran that day: its file's
  /// `once a day: true` line (never the dream's; API 178).
  final bool onceADay;

  /// Why its file doesn't read, in words; empty when it reads.
  final String problem;

  /// When Nushi first saw it.
  final DateTime? added;

  /// Its next slot, and for "sometime" that slot's window's end.
  final DateTime? next;
  final DateTime? nextEnd;

  /// Its last run that ended, and the run going now.
  final ScheduleRunRow? last;
  final ScheduleRunRow? running;

  @override
  bool operator ==(Object other) =>
      other is ScheduleRow &&
      other.file == file &&
      other.name == name &&
      other.when == when &&
      other.words == words &&
      other.on == on &&
      other.dream == dream &&
      other.late == late &&
      other.onceADay == onceADay &&
      other.problem == problem &&
      other.added == added &&
      other.next == next &&
      other.nextEnd == nextEnd &&
      other.last == last &&
      other.running == running;

  @override
  int get hashCode => Object.hash(
    file,
    name,
    when,
    words,
    on,
    dream,
    late,
    onceADay,
    problem,
    added,
    next,
    nextEnd,
    last,
    running,
  );
}

/// What the schedule sheet saves of a schedule (the daemon's
/// `SaveScheduleRequest`, API 171): its header's lines and its task. The
/// sheet edits a file that exists; it makes none.
@immutable
final class ScheduleEdit {
  const new({
    required this.file,
    this.name = '',
    this.when = '',
    this.task = '',
    this.on = false,
    this.late = false,
    this.onceADay = false,
  });

  /// Its file name in `schedules/` ("morning-prep.md").
  final String file;
  final String name;

  /// Its when as written ("weekdays 08:00").
  final String when;

  /// The text sent at each run; `dream.md`'s is the user's consolidation
  /// rules.
  final String task;
  final bool on;

  /// A missed slot runs once at the first chance (`late: run`); ignored
  /// for the dream, which always runs late.
  final bool late;

  /// A slot is skipped when it already ran that day (`once a day:
  /// true`, API 178); ignored for the dream. A daemon below it drops it.
  final bool onceADay;

  /// The request that saves it, or with [checkOnly] only reads its when.
  SaveScheduleRequest request({bool checkOnly = false}) => SaveScheduleRequest(
    file: file,
    name: name,
    when: when,
    task: task,
    on: on,
    late: late,
    onceADay: onceADay,
    // Unset when false, as the daemon's default.
    checkOnly: checkOnly ? true : null,
  );

  @override
  bool operator ==(Object other) =>
      other is ScheduleEdit &&
      other.file == file &&
      other.name == name &&
      other.when == when &&
      other.task == task &&
      other.on == on &&
      other.late == late &&
      other.onceADay == onceADay;

  @override
  int get hashCode => Object.hash(file, name, when, task, on, late, onceADay);
}

/// A time the daemon sends in Unix milliseconds; null for 0, none.
DateTime? _time(int ms) =>
    ms == 0 ? null : DateTime.fromMillisecondsSinceEpoch(ms);

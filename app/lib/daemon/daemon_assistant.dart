part of 'daemon.dart';

/// The daemon's API with the assistant's calls (GetAssistant,
/// SetAssistant, ListSchedules, SetScheduleOn, RunScheduleNow; ADR 0168):
/// an older daemon has no assistant, and the app asks it nothing of one.
const assistantApi = 170;

/// The assistant and its schedules, as the daemon says them: asked for
/// as each events subscription starts, and again as its two events say
/// they changed.
extension DaemonAssistant on Daemon {
  /// Whether the daemon, as last seen, has the assistant's calls.
  bool get hasAssistant => daemonApi >= assistantApi;

  /// Asks the daemon for the assistant as it stands into [Daemon.assistant],
  /// and, on the Mac, for its schedules while it's on. Below
  /// [assistantApi] nothing is asked: there's no assistant.
  Future<void> fetchAssistant() async {
    if (!hasAssistant) return _noAssistant();
    final r = await client.getAssistant(GetAssistantRequest());
    _tookAssistant(r.assistant, instructions: r.instructions);
  }

  /// Turns the assistant on (on [agent], '' for the one it had, with the
  /// user's words [about] himself for a home made now) or off. A Turn on
  /// that fails for a reason the user can fix answers with its
  /// [AssistantState.problem], not an error. Ends once [Daemon.assistant]
  /// shows the answer, Nushi's instructions included.
  Future<AssistantState> setAssistant({
    required bool on,
    String agent = '',
    String about = '',
  }) async {
    final r = await client.setAssistant(
      SetAssistantRequest(on: on, agent: agent, about: about),
    );
    _tookAssistant(r.assistant);
    // Nushi's instructions come with GetAssistant only.
    if (r.assistant.on) await fetchAssistant();
    return assistant.value ?? AssistantState.of(r.assistant);
  }

  /// Asks the daemon for the assistant's schedules into
  /// [Daemon.schedules]: the Mac's only, and only while it's on; none
  /// otherwise.
  Future<void> fetchSchedules() async {
    if (remote || !hasAssistant || !(assistant.value?.on ?? false)) {
      schedules.value = const [];
      return;
    }
    final r = await client.listSchedules(ListSchedulesRequest());
    final rows = [for (final s in r.schedules) ScheduleRow.of(s)];
    if (!listEquals(rows, schedules.value)) schedules.value = rows;
  }

  /// Turns the schedule in [file] on or off; ends once [Daemon.schedules]
  /// shows it.
  Future<void> setScheduleOn(String file, {required bool on}) async {
    await client.setScheduleOn(SetScheduleOnRequest(file: file, on: on));
    await fetchSchedules();
  }

  /// Runs the schedule in [file] now (`dream.md`'s is Dream now); ends
  /// once [Daemon.schedules] shows its run.
  Future<void> runScheduleNow(String file) async {
    await client.runScheduleNow(RunScheduleNowRequest(file: file));
    await fetchSchedules();
  }

  /// The assistant as the daemon said it, in GetAssistant's answer, Set
  /// Assistant's, or its event, which carry no [instructions]: the last
  /// ones stay. Its schedules are asked for as it comes on, and go as it
  /// goes off.
  void _tookAssistant(Assistant a, {String? instructions}) {
    final was = assistant.value;
    final now = AssistantState.of(
      a,
      instructions: instructions ?? was?.instructions ?? '',
    );
    assistant.value = now;
    if (!now.on) {
      schedules.value = const [];
    } else if (!(was?.on ?? false)) {
      fetchSchedules().ignore();
    }
  }

  /// The daemon has no assistant (it's older than [assistantApi]).
  void _noAssistant() {
    assistant.value = null;
    schedules.value = const [];
  }

  /// The assistant's two events, which name no chat.
  void _assistantEvent(EventsResponse e) {
    if (e.hasAssistant()) {
      _tookAssistant(e.assistant);
    } else if (e.schedulesChanged) {
      fetchSchedules().ignore();
    }
  }
}

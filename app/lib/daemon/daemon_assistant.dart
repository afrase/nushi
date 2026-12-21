part of 'daemon.dart';

/// The daemon's API with the assistant's calls (GetAssistant,
/// SetAssistant, ListSchedules, SetScheduleOn, RunScheduleNow; ADR 0168):
/// an older daemon has no assistant, and the app asks it nothing of one.
const assistantApi = 170;

/// The daemon's API with the assistant's beta 2 calls (SetAssistantAgent,
/// SetAssistantOffers, ListDreams, UndoDream, RestoreAssistantFile,
/// SaveSchedule, DeleteSchedule, StopScheduleRun; GetAssistant's dream
/// steps and Assistant's offers): an older daemon's assistant has none of
/// them, and the app asks it none.
const assistantBeta2Api = 171;

/// The daemon's API with ListAssistantNotes, Today's Notes: below it the
/// column leaves Notes out.
const assistantNotesApi = 172;

/// The daemon's API with the assistant's To do list as a plain list
/// (ListTodo with each item's body, AddTodo, ChangeTodo with its body op,
/// and the todo_changed event): below it the app shows no To do page or
/// card.
const todoApi = 176;

/// The daemon's API with a schedule's once a day line (Schedule's and
/// SaveScheduleRequest's once_a_day): below it the sheet's Once a day
/// switch is off, saying why.
const onceADayApi = 178;

/// What a beta 2 control of the assistant says while the daemon running
/// is below [assistantBeta2Api], beside it or as its error.
const assistantBeta2Why =
    'Restart the daemon to use this. The one running is older than the app.';

/// The assistant and its schedules, as the daemon says them: asked for
/// as each events subscription starts, and again as its two events say
/// they changed.
extension DaemonAssistant on Daemon {
  /// Whether the daemon, as last seen, has the assistant's calls.
  bool get hasAssistant => daemonApi >= assistantApi;

  /// Whether the daemon, as last seen, has the assistant's beta 2 calls.
  bool get hasAssistantBeta2 => daemonApi >= assistantBeta2Api;

  /// Whether the daemon, as last seen, lists the assistant's notes.
  bool get hasAssistantNotes => daemonApi >= assistantNotesApi;

  /// Whether the daemon, as last seen, has the assistant's To do list.
  bool get hasTodo => daemonApi >= todoApi;

  /// Whether the daemon, as last seen, reads a schedule's once a day line.
  bool get hasOnceADay => daemonApi >= onceADayApi;

  /// The newest [limit] of the documents the assistant wrote in its
  /// home's `notes/`, newest change first, and how many there are.
  Future<NotesList> listAssistantNotes({int limit = 0}) async {
    final r = await client.listAssistantNotes(
      ListAssistantNotesRequest(limit: limit),
    );
    return NotesList.of(r);
  }

  /// Asks the daemon for the assistant as it stands into [Daemon.assistant],
  /// and, on the Mac, for its schedules while it's on. Below
  /// [assistantApi] nothing is asked: there's no assistant.
  Future<void> fetchAssistant() async {
    if (!hasAssistant) return _noAssistant();
    final r = await client.getAssistant(GetAssistantRequest());
    final wasOn = assistant.value?.on ?? false;
    _tookAssistant(
      r.assistant,
      instructions: r.instructions,
      dreamSteps: r.dreamSteps,
    );
    // A new subscription (the daemon restarted) may have missed a dream,
    // a run's end or a schedule's change, and a change to the list (listed
    // already when it just came on).
    if (dreamsAsked) fetchDreams().ignore();
    if (wasOn) {
      fetchSchedules().ignore();
      todo.sync();
    }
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
      _noSchedules();
      return;
    }
    final r = await client.listSchedules(ListSchedulesRequest());
    final rows = [for (final s in r.schedules) ScheduleRow.of(s)];
    if (!listEquals(rows, schedules.value)) schedules.value = rows;
    schedulesListed.value = true;
    schedulesSeen.value++;
  }

  /// Turns the schedule in [file] on or off; ends once [Daemon.schedules]
  /// shows it.
  Future<void> setScheduleOn(String file, {required bool on}) async {
    await client.setScheduleOn(SetScheduleOnRequest(file: file, on: on));
    await fetchSchedules();
  }

  /// Runs the schedule in [file] now (`dream.md`'s is Consolidate now);
  /// ends once [Daemon.schedules] shows its run.
  Future<void> runScheduleNow(String file) async {
    await client.runScheduleNow(RunScheduleNowRequest(file: file));
    await fetchSchedules();
  }

  /// Switches the assistant to [agent] (its chat carries on in a fresh
  /// session there); ends once [Daemon.assistant] shows it, Nushi's
  /// instructions for that agent included. A refusal (a turn running, a
  /// side chat open) is the call's error, in words to show.
  Future<AssistantState> setAssistantAgent(String agent) async {
    _needsBeta2();
    final r = await client.setAssistantAgent(
      SetAssistantAgentRequest(agent: agent),
    );
    return await _tookAnd(r.assistant);
  }

  /// Turns the assistant's offers on or off (the home's `options.json`),
  /// which also writes again one that doesn't read; ends once
  /// [Daemon.assistant] shows it.
  Future<AssistantState> setAssistantOffers({required bool on}) async {
    _needsBeta2();
    final r = await client.setAssistantOffers(
      SetAssistantOffersRequest(on: on),
    );
    return await _tookAnd(r.assistant);
  }

  /// Says the assistant's place opened (its Memory page and its tab's
  /// dot show the dreams): they're listed now if they aren't yet, and
  /// again on each schedules_changed until the assistant goes off.
  void askDreams() {
    dreamsAsked = true;
    if (dreams.value == null) fetchDreams().ignore();
  }

  /// Asks the daemon for the dream runs into [Daemon.dreams]: the Mac's
  /// only, and only while the assistant is on; null otherwise.
  /// A failure is kept in [Daemon.dreamsError] too, for the pages to say
  /// in their place.
  Future<void> fetchDreams() async {
    if (!_dreamsHere) return _noDreams(asked: dreamsAsked);
    final ListDreamsResponse r;
    try {
      r = await client.listDreams(ListDreamsRequest());
    } on connect.ConnectException catch (e) {
      if (_dreamsHere) dreamsError.value = e.message;
      rethrow;
    }
    if (!_dreamsHere) return;
    dreamsError.value = '';
    final now = DreamsState.of(r);
    if (now != dreams.value) dreams.value = now;
  }

  /// Undoes the dream [run] (the one [DreamsState.next] names); ends once
  /// [Daemon.dreams] shows it, and answers the run as it stands (undone,
  /// or with the folder a clash put its files in).
  Future<DreamRow> undoDream(String run) async {
    _needsBeta2();
    final r = await client.undoDream(UndoDreamRequest(run: run));
    await fetchDreams();
    return DreamRow.of(r.dream);
  }

  /// Brings back [what] as it was before the dream [run]; ends once
  /// [Daemon.dreams] and [Daemon.schedules] show it.
  Future<void> restoreAssistantFile(RestoreWhat what, String run) async {
    _needsBeta2();
    await client.restoreAssistantFile(
      RestoreAssistantFileRequest(what: what.name, run: run),
    );
    await Future.wait([fetchDreams(), fetchSchedules()]);
  }

  /// Saves [edit] from the schedule sheet, or with [checkOnly] only reads
  /// its when, writing nothing; answers the row as it reads (its when in
  /// words, or its problem), and once saved, ends once [Daemon.schedules]
  /// shows it.
  Future<ScheduleRow> saveSchedule(
    ScheduleEdit edit, {
    bool checkOnly = false,
  }) async {
    _needsBeta2();
    final r = await client.saveSchedule(edit.request(checkOnly: checkOnly));
    if (!checkOnly) await fetchSchedules();
    return ScheduleRow.of(r.schedule);
  }

  /// Deletes the prompt schedule in [file] (the home's history keeps it);
  /// ends once [Daemon.schedules] shows it gone.
  Future<void> deleteSchedule(String file) async {
    _needsBeta2();
    await client.deleteSchedule(DeleteScheduleRequest(file: file));
    await fetchSchedules();
  }

  /// Stops the run of the schedule in [file] going now (`dream.md`'s is
  /// the dream); ends once [Daemon.schedules] shows it ended.
  Future<void> stopScheduleRun(String file) async {
    _needsBeta2();
    await client.stopScheduleRun(StopScheduleRunRequest(file: file));
    await fetchSchedules();
  }

  /// Fails a beta 2 call to a daemon below [assistantBeta2Api], which
  /// would refuse it unsaid, with [assistantBeta2Why].
  void _needsBeta2() {
    if (!hasAssistantBeta2) {
      throw connect.ConnectException(
        connect.Code.unimplemented,
        assistantBeta2Why,
      );
    }
  }

  /// Takes the assistant [a] a beta 2 call answered, then asks for it
  /// again for Nushi's instructions, which the answer leaves out and the
  /// change may have changed (another agent's, offers' Next steps).
  Future<AssistantState> _tookAnd(Assistant a) async {
    _tookAssistant(a);
    if (a.on) await fetchAssistant();
    return assistant.value ?? AssistantState.of(a);
  }

  /// Whether the dreams are listed here: the Mac's, from a daemon with the
  /// call, while the assistant is on.
  bool get _dreamsHere =>
      !remote && hasAssistantBeta2 && (assistant.value?.on ?? false);

  /// No dreams: the assistant is off, or the daemon lists none; [asked]
  /// keeps whether a page asked for them.
  void _noDreams({bool asked = false}) {
    dreams.value = null;
    dreamsError.value = '';
    dreamsAsked = asked;
  }

  /// The assistant as the daemon said it, in GetAssistant's answer, Set
  /// Assistant's, or its event, which carry no [instructions] nor
  /// [dreamSteps]: the last ones stay. Its schedules are asked for as it
  /// comes on, and go as it goes off, its dreams with them.
  void _tookAssistant(Assistant a, {String? instructions, String? dreamSteps}) {
    final was = assistant.value;
    final now = AssistantState.of(
      a,
      instructions: instructions ?? was?.instructions ?? '',
      dreamSteps: dreamSteps ?? was?.dreamSteps ?? '',
    );
    assistant.value = now;
    if (!now.on) {
      _noSchedules();
      _noDreams();
      todo.sync();
      _dropAssistantChat();
      _changed();
      return;
    }
    if (!(was?.on ?? false)) {
      fetchSchedules().ignore();
      todo.sync();
    }
    // Turned on while the app runs: its chat, which the next list would
    // bring, is asked for now (the first list brings it itself).
    if (chatsListed &&
        now.chatId.isNotEmpty &&
        assistantChat?.id != now.chatId) {
      _fetchAssistantChat(now.chatId).ignore();
    }
  }

  /// Takes the assistant's chat [id] from the daemon, as a list would.
  Future<void> _fetchAssistantChat(String id) async {
    final r = await client.getChat(GetChatRequest(chatId: id, recent: 1));
    if (!r.chat.assistant || assistant.value?.chatId != id) return;
    _chat(r.chat);
    _changed();
  }

  /// No schedules: the assistant is off, or there's none.
  void _noSchedules() {
    schedules.value = const [];
    schedulesListed.value = false;
  }

  /// The daemon has no assistant (it's older than [assistantApi]).
  void _noAssistant() {
    assistant.value = null;
    _noSchedules();
    _noDreams();
    todo.sync();
    _dropAssistantChat();
  }

  /// Whether [id] is the assistant's chat, held or not: a list the daemon
  /// sends of every chat (Chat history, usage) leaves it out.
  bool isAssistantChat(String id) =>
      id.isNotEmpty &&
      (id == assistantChat?.id || id == assistant.value?.chatId);

  /// Whether [id] is the side chat open beside the assistant's chat: a
  /// fork of its session in its home, whose replies end in offers too.
  bool isAssistantSide(String id) =>
      id.isNotEmpty && assistantChat?.side.value?.id == id;

  /// Whether [folder] is the assistant's home, which no list of recent
  /// folders offers.
  bool isAssistantHome(String folder) =>
      folder.isNotEmpty &&
      (folder == assistant.value?.home || folder == assistantChat?.folder);

  /// The assistant's chat [c] as listed: the one held, or a new one in its
  /// place.
  ChatState _assistantChat(Chat c) {
    if (assistantChat case final held? when held.id == c.id) return held;
    _dropAssistantChat();
    return assistantChat = ChatState(c.id, c.folder);
  }

  /// Lets the assistant's chat go (turned off, or gone): what's kept for
  /// it (its draft, its look) stays, for when it's on again.
  void _dropAssistantChat() {
    final chat = assistantChat;
    if (chat == null) return;
    if (place is AssistantPlace) {
      place = const ChatPlace();
      _leaveAssistant(show: true);
    }
    assistantChat = null;
    if (selectedId == chat.id) selectedId = null;
    _letChatGo(chat);
  }

  /// The assistant's three events, which name no chat.
  void _assistantEvent(EventsResponse e) {
    if (e.hasTodoChanged()) {
      todo.changed();
    } else if (e.hasAssistant()) {
      _tookAssistant(e.assistant);
    } else if (e.schedulesChanged) {
      _schedulesChanged().ignore();
    }
  }

  /// The schedules changed, or their runs: listed again, and the dreams,
  /// once a page asked for them, when the listing says they may have
  /// changed too: `dream.md`'s row changed (a dream started or ended), or
  /// no row did (an Undo and a Restore send the event as well). Another
  /// schedule's run, which an hourly one sends all day, is none of theirs.
  Future<void> _schedulesChanged() async {
    final was = schedules.value;
    await fetchSchedules();
    final now = schedules.value;
    if (dreamsAsked &&
        (identical(now, was) || _dreamRow(now) != _dreamRow(was))) {
      await fetchDreams();
    }
  }

  static ScheduleRow? _dreamRow(List<ScheduleRow> rows) =>
      rows.where((r) => r.dream).firstOrNull;
}

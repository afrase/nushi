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
      _noSchedules();
      return;
    }
    final r = await client.listSchedules(ListSchedulesRequest());
    final rows = [for (final s in r.schedules) ScheduleRow.of(s)];
    if (!listEquals(rows, schedules.value)) schedules.value = rows;
    schedulesListed.value = true;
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
      _noSchedules();
      _dropAssistantChat();
      _changed();
      return;
    }
    if (!(was?.on ?? false)) fetchSchedules().ignore();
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
    _dropAssistantChat();
  }

  /// Whether [id] is the assistant's chat, held or not: a list the daemon
  /// sends of every chat (Chat history, usage) leaves it out.
  bool isAssistantChat(String id) =>
      id.isNotEmpty &&
      (id == assistantChat?.id || id == assistant.value?.chatId);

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

  /// The assistant's two events, which name no chat.
  void _assistantEvent(EventsResponse e) {
    if (e.hasAssistant()) {
      _tookAssistant(e.assistant);
    } else if (e.schedulesChanged) {
      fetchSchedules().ignore();
    }
  }
}

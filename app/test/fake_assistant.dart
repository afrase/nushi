import 'package:connectrpc/connect.dart';
import 'package:fixnum/fixnum.dart';
import 'package:nushi/daemon/daemon.dart'
    show apiVersion, assistantApi, assistantBeta2Api, assistantNotesApi;
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';

import 'fake_daemon.dart' show FakeDaemon, chat;
import 'fixture_now.dart';

/// The assistant's chat's id in [FakeAssistant].
const assistantChatId = 'assistant';

/// The assistant's home in [FakeAssistant] (`~/.nushi/assistant`, in an
/// invented home folder).
const assistantHome = '/Users/me/.nushi/assistant';

/// The assistant's side of [FakeDaemon] (ADR 0168): what GetAssistant,
/// SetAssistant, ListSchedules, SetScheduleOn and RunScheduleNow answer,
/// and beta 2's calls (API 171: the agent switch, offers, dreams and the
/// schedule sheet), what they were asked, and the two events. Never
/// turned on, and at the app's API, unless a test says otherwise.
mixin FakeAssistant {
  /// The daemon's chats ([FakeDaemon.chats]); the assistant's is one,
  /// listed only while it's on.
  List<Chat> get chats;

  /// Sends [e] to whoever is subscribed, as the daemon does.
  void send(EventsResponse e);

  /// What GetChat answers for each chat ([FakeDaemon.chatItems]).
  Map<String, List<Item>> get chatItems;

  /// What ListAgents answers ([FakeDaemon.agents]).
  List<Agent> get agents;

  /// The daemon's API, as Ping answers it: an older daemon's for a test
  /// of one without the assistant (`assistantApi - 1`).
  int api = apiVersion;

  /// The assistant as GetAssistant answers it: never turned on until a
  /// test turns it on ([assistantOn]) or the app does (SetAssistant).
  Assistant assistant = Assistant();

  /// Nushi's instructions for it, as GetAssistant answers them while it's
  /// on (invented).
  String instructions =
      'You are the assistant of one person. Keep your notes in memory/.';

  /// Why a Turn on fails when set (git missing): SetAssistant then
  /// answers the assistant off with it as its problem, as the daemon
  /// answers a Turn on that fails for a reason the user can fix.
  String? turnOnProblem;

  /// Each SetAssistant, SetScheduleOn and RunScheduleNow asked for.
  final assistantSets = <SetAssistantRequest>[];
  final schedulesSetOn = <SetScheduleOnRequest>[];
  final runsNow = <RunScheduleNowRequest>[];

  /// What ListSchedules answers, in file name order.
  List<Schedule> schedules = [];

  /// The dream's built-in steps, as GetAssistant answers them while it's
  /// on (invented).
  String dreamSteps =
      '1. Read the day files.\n2. Keep what matters in MEMORY.md.\n'
      '3. Drop what no longer holds.';

  /// What ListDreams answers: the runs, newest first, and the run the
  /// next Undo steps back ('' for none). UndoDream marks the run it names
  /// undone and names the next older one still in place.
  List<Dream> dreams = [];
  String nextDream = '';

  /// The files UndoDream's answer names as kept, the run's added files
  /// that changed since (none unless a test sets them).
  List<String> undoKept = [];

  /// What ListAssistantNotes answers: the notes, newest change first,
  /// the first of the request's limit of them, and [notesTotal] (their
  /// count when null).
  List<AssistantNote> notes = [];
  int? notesTotal;

  /// Each ListAssistantNotes asked for.
  final notesAsked = <ListAssistantNotesRequest>[];

  /// Each of beta 2's calls asked for, in order (API 171): the agent
  /// switch, offers, dreams, Restore and the schedule sheet's.
  final beta2Calls = <Object>[];

  /// What ListMcpServers answers for a folder, by folder (the assistant's
  /// home, [assistantHome], most of all), whatever agent is asked; a
  /// folder not in it goes on to the test's own answer.
  final mcpServersIn = <String, List<McpServer>>{};

  /// A daemon of beta 1 (API 170): the assistant, without beta 2's calls.
  void beforeBeta2() => api = assistantBeta2Api - 1;

  /// The home's `options.json` as the daemon last read it: offers [on],
  /// or with [problem] unreadable (offers keep [on], the last good
  /// value). Sends nothing: [sendAssistant] tells the app.
  void offers({required bool on, String problem = ''}) =>
      assistant = assistant.deepCopy()
        ..offersOff = !on
        ..offersProblem = problem;

  /// The assistant's chat's items, as GetChat answers them.
  List<Item> get assistantChatItems => chatItems[assistantChatId] ?? [];
  set assistantChatItems(List<Item> items) =>
      chatItems[assistantChatId] = items;

  /// Says Nushi reads the MCP servers of the agents in [kinds] and of no
  /// other (the agents' `mcp`, which the fake's list leaves unset).
  void readsMcpOf(Set<String> kinds) {
    for (final a in agents) {
      a.mcp = kinds.contains(a.name);
    }
  }

  /// Turns the assistant on, as Turn on leaves it: on [agent], its chat
  /// [assistantChatId] in [assistantHome] among [chats] (made once, with
  /// [title]), listed from now on. Sends nothing: the app, once
  /// subscribed, is told by [sendAssistant].
  void assistantOn({String agent = 'claude', String title = 'Assistant'}) {
    assistant = Assistant(
      on: true,
      chatId: assistantChatId,
      agent: agent,
      home: assistantHome,
    );
    if (!chats.any((c) => c.id == assistantChatId)) {
      chats.add(
        chat(assistantChatId, agent, title, folder: assistantHome)
          ..assistant = true,
      );
    }
  }

  /// Turns it off, as Turn off leaves it: its chat and home kept, its
  /// chat no longer listed.
  void assistantOff() => assistant = assistant.deepCopy()
    ..on = false
    ..problem = '';

  /// Tells the subscribed app the assistant as it stands (its event).
  void sendAssistant() => send(EventsResponse(assistant: assistant));

  /// Tells the subscribed app its schedules changed (their event).
  void sendSchedulesChanged() => send(EventsResponse(schedulesChanged: true));

  /// Whether ListChats lists [c]: the assistant's chat only while it's on.
  bool listsChat(Chat c) => !c.assistant || assistant.on;

  /// The fake's answer to one of the assistant's calls, else null. A
  /// daemon older than [assistantApi] has none of them: the fake then
  /// refuses them, and fails the test that asks.
  Object? answerAssistant(Object input) => switch (input) {
    ListMcpServersRequest(:final folder)
        when mcpServersIn.containsKey(folder) =>
      ListMcpServersResponse(servers: mcpServersIn[folder]),
    _ when api < assistantApi => null,
    GetAssistantRequest() => GetAssistantResponse(
      assistant: assistant,
      instructions: assistant.on ? instructions : '',
      dreamSteps: assistant.on && api >= assistantBeta2Api ? dreamSteps : '',
    ),
    final SetAssistantRequest r => _set(r),
    ListSchedulesRequest() => ListSchedulesResponse(schedules: schedules),
    final SetScheduleOnRequest r => _setOn(r),
    final RunScheduleNowRequest r => _runNow(r),
    _ when api < assistantBeta2Api => null,
    final SetAssistantAgentRequest r => _setAgent(r),
    final SetAssistantOffersRequest r => _setOffers(r),
    ListDreamsRequest() => ListDreamsResponse(dreams: dreams, next: nextDream),
    final UndoDreamRequest r => _undo(r),
    final RestoreAssistantFileRequest r => _restore(r),
    final SaveScheduleRequest r => _save(r),
    final DeleteScheduleRequest r => _delete(r),
    final StopScheduleRunRequest r => _stop(r),
    _ when api < assistantNotesApi => null,
    final ListAssistantNotesRequest r => _notes(r),
    _ => null,
  };

  /// The notes, the first of [r]'s limit of them.
  ListAssistantNotesResponse _notes(ListAssistantNotesRequest r) {
    notesAsked.add(r);
    return ListAssistantNotesResponse(
      notes: r.limit > 0 ? notes.take(r.limit) : notes,
      total: notesTotal ?? notes.length,
    );
  }

  /// The switch: the assistant and its chat on [r]'s agent, and a switch
  /// that waited dropped, as the daemon does (also for the agent it runs
  /// on).
  SetAssistantAgentResponse _setAgent(SetAssistantAgentRequest r) {
    beta2Calls.add(r);
    assistant = assistant.deepCopy()
      ..agent = r.agent
      ..agentNext = ''
      ..agentNextSideChat = false;
    for (final c in chats.where((c) => c.id == assistant.chatId)) {
      c.agent = r.agent;
    }
    sendAssistant();
    return SetAssistantAgentResponse(assistant: assistant);
  }

  /// Offers on or off, `options.json` written again (no problem left).
  SetAssistantOffersResponse _setOffers(SetAssistantOffersRequest r) {
    beta2Calls.add(r);
    assistant = assistant.deepCopy()
      ..offersOff = !r.on
      ..offersProblem = '';
    sendAssistant();
    return SetAssistantOffersResponse(assistant: assistant);
  }

  /// Marks [r]'s run undone now; the next Undo steps back the next older
  /// run still in place.
  UndoDreamResponse _undo(UndoDreamRequest r) {
    beta2Calls.add(r);
    final at = dreams.indexWhere((d) => d.run == r.run);
    if (at < 0) {
      throw ConnectException(
        Code.failedPrecondition,
        'Only the newest dream still in place can be undone.',
      );
    }
    final undone = dreams[at]
      ..undone = Int64(fixtureNow.millisecondsSinceEpoch);
    nextDream =
        dreams.skip(at + 1).where((d) => d.undone == 0).firstOrNull?.run ?? '';
    sendSchedulesChanged();
    return UndoDreamResponse(dream: undone.deepCopy()..kept.addAll(undoKept));
  }

  RestoreAssistantFileResponse _restore(RestoreAssistantFileRequest r) {
    beta2Calls.add(r);
    sendSchedulesChanged();
    return RestoreAssistantFileResponse();
  }

  /// [r]'s schedule as the sheet would leave it (its words unchanged:
  /// the fake reads no when); written unless it only checks.
  SaveScheduleResponse _save(SaveScheduleRequest r) {
    beta2Calls.add(r);
    final at = _scheduleAt(r.file);
    final saved = schedules[at].deepCopy()
      ..name = r.name
      ..when = r.when
      ..on = r.on
      ..late = r.late
      ..onceADay = r.onceADay;
    if (!r.checkOnly) {
      schedules[at] = saved;
      sendSchedulesChanged();
    }
    return SaveScheduleResponse(schedule: saved);
  }

  DeleteScheduleResponse _delete(DeleteScheduleRequest r) {
    beta2Calls.add(r);
    schedules.removeAt(_scheduleAt(r.file));
    sendSchedulesChanged();
    return DeleteScheduleResponse();
  }

  /// [r]'s run going now ends as interrupted, its last run.
  StopScheduleRunResponse _stop(StopScheduleRunRequest r) {
    beta2Calls.add(r);
    final s = schedules[_scheduleAt(r.file)];
    if (s.hasRunning()) {
      s
        ..last = (s.running.deepCopy()
          ..outcome = 'interrupted'
          ..ended = Int64(fixtureNow.millisecondsSinceEpoch))
        ..clearRunning();
    }
    sendSchedulesChanged();
    return StopScheduleRunResponse();
  }

  /// Where [file] is in [schedules]; NotFound as the daemon's when none.
  int _scheduleAt(String file) {
    final at = schedules.indexWhere((s) => s.file == file);
    if (at < 0) throw ConnectException(Code.notFound, 'No schedule $file');
    return at;
  }

  SetAssistantResponse _set(SetAssistantRequest r) {
    assistantSets.add(r);
    if (!r.on) {
      assistantOff();
    } else if (turnOnProblem case final why?) {
      assistant = assistant.deepCopy()
        ..on = false
        ..problem = why;
    } else {
      final kept = assistant.agent;
      assistantOn(
        agent: r.agent.isNotEmpty
            ? r.agent
            : kept.isNotEmpty
            ? kept
            : 'claude',
      );
      send(
        EventsResponse(
          chatId: assistantChatId,
          chat: chats.firstWhere((c) => c.id == assistantChatId),
        ),
      );
    }
    sendAssistant();
    return SetAssistantResponse(assistant: assistant);
  }

  SetScheduleOnResponse _setOn(SetScheduleOnRequest r) {
    schedulesSetOn.add(r);
    for (final s in schedules.where((s) => s.file == r.file)) {
      s.on = r.on;
    }
    sendSchedulesChanged();
    return SetScheduleOnResponse();
  }

  RunScheduleNowResponse _runNow(RunScheduleNowRequest r) {
    runsNow.add(r);
    for (final s in schedules.where((s) => s.file == r.file)) {
      s.running = ScheduleRun(
        id: 'run-now-${runsNow.length}',
        file: s.file,
        name: s.name,
        started: Int64(fixtureNow.millisecondsSinceEpoch),
      );
    }
    sendSchedulesChanged();
    return RunScheduleNowResponse();
  }
}

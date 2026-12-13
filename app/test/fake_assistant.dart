import 'package:fixnum/fixnum.dart';
import 'package:nushi/daemon/daemon.dart' show apiVersion, assistantApi;
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';

import 'fake_daemon.dart' show FakeDaemon, chat;
import 'fixture_now.dart';

/// The assistant's chat's id in [FakeAssistant].
const assistantChatId = 'assistant';

/// The assistant's home in [FakeAssistant] (`<data>/assistant/home`,
/// an invented data folder).
const assistantHome = '/Users/me/Nushi/assistant/home';

/// The assistant's side of [FakeDaemon] (ADR 0168): what GetAssistant,
/// SetAssistant, ListSchedules, SetScheduleOn and RunScheduleNow answer,
/// what they were asked, and the two events. Never turned on, and at the
/// app's API, unless a test says otherwise.
mixin FakeAssistant {
  /// The daemon's chats ([FakeDaemon.chats]); the assistant's is one,
  /// listed only while it's on.
  List<Chat> get chats;

  /// Sends [e] to whoever is subscribed, as the daemon does.
  void send(EventsResponse e);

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
    _ when api < assistantApi => null,
    GetAssistantRequest() => GetAssistantResponse(
      assistant: assistant,
      instructions: assistant.on ? instructions : '',
    ),
    final SetAssistantRequest r => _set(r),
    ListSchedulesRequest() => ListSchedulesResponse(schedules: schedules),
    final SetScheduleOnRequest r => _setOn(r),
    final RunScheduleNowRequest r => _runNow(r),
    _ => null,
  };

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

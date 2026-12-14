import 'package:fixnum/fixnum.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/actions/app_actions.dart';
import 'package:nushi/assistant/assistant_header.dart';
import 'package:nushi/chats/chat.dart';
import 'package:nushi/chats/chat_menu.dart';
import 'package:nushi/chats/details_panel.dart';
import 'package:nushi/chats/rewind_picker.dart';
import 'package:nushi/chats/side_chat.dart';
import 'package:nushi/composer/composer.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/main.dart';
import 'package:nushi/transcript/transcript.dart' show Transcript;
import 'package:nushi/usage/usage.dart';

import 'assistant_fixture.dart';
import 'fake_daemon.dart';
import 'harness.dart';

// What the assistant's chat is never offered (ADR 0168): no Fork, Rename,
// Pin, Color, Archive, Delete or Rewind in any menu, the palette or the
// app's actions, no context meter and no Compact; its pages are its tabs.

const _today = AssistantPlace(AssistantPage.today);
const _schedules = AssistantPlace(AssistantPage.schedules);

/// The acts never offered for its chat.
const Set<Act> _never = {
  Act.fork,
  Act.rename,
  Act.pin,
  Act.archive,
  Act.unarchive,
  Act.delete,
  Act.rewind,
};

/// The window on [place]: the assistant's, or chat c's.
Future<Daemon> _open(WidgetTester tester, {Place place = _today}) async {
  viewport(tester, const Size(1700, 900));
  final fake = withAssistant(
    FakeDaemon([chat('c', 'claude', 'Prune the roses')]),
  );
  // Both say they can be forked and rewound, and list Compact.
  for (final c in fake.chats) {
    c.status = ChatStatus(canFork: true, canRewind: true);
  }
  final d = await fake.connect(tester);
  d.select('c');
  if (place != const ChatPlace()) d.go(place);
  await tester.pumpWidget(NushiApp(daemon: d));
  await tester.pumpAndSettle();
  for (final c in d.everyChat) {
    c.commands = [Command(name: 'compact', description: 'Compact')];
  }
  return d;
}

BuildContext _context(WidgetTester tester) =>
    tester.element(find.byType(Scaffold).first);

/// The acts of the app's actions that apply now.
Set<Act> _enabled(WidgetTester tester, Daemon d) => {
  for (final a in appActions(_context(tester), d))
    if (a.enabled) a.act,
};

void main() {
  setUpAll(loadFonts);

  testWidgets('in its place none of them applies, and Find, Stop and the '
      'side chat still do', (tester) async {
    final d = await _open(tester);
    final on = _enabled(tester, d);
    expect(on.intersection(_never), isEmpty);
    expect(on, containsAll({Act.find, Act.sideChat, Act.reload}));
    expect(on.intersection({Act.chat, Act.changes, Act.details}), isEmpty);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a chat of its own still has them', (tester) async {
    final d = await _open(tester, place: const ChatPlace());
    expect(
      _enabled(tester, d),
      containsAll({Act.fork, Act.rename, Act.pin, Act.archive, Act.delete}),
    );
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('its chat’s menu has none of them, and no Color', (tester) async {
    final d = await _open(tester);
    final words = [
      for (final e in chatMenu(
        _context(tester),
        d.assistantChat!,
        d,
        onRename: () {},
      ))
        e.label,
    ];
    expect(words, isNot(contains('Color')));
    for (final w in ['Fork', 'Rename', 'Pin', 'Archive', 'Delete…']) {
      expect(words, isNot(contains(w)));
    }
    expect(words, contains('Side chat'));
    // A chat's own menu keeps them.
    final theirs = [
      for (final e in chatMenu(
        _context(tester),
        d.chats['c']!,
        d,
        onRename: () {},
      ))
        e.label,
    ];
    expect(theirs, containsAll(['Color', 'Fork', 'Rename', 'Delete…']));
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('no context meter and no Compact, even in a details panel', (
    tester,
  ) async {
    final d = await _open(tester);
    final chat = d.assistantChat!
      ..apply(
        EventsResponse(
          seq: Int64(1000),
          chatId: assistantChatId,
          usage: Usage(contextUsed: Int64(500), contextSize: Int64(1000)),
        ),
      );
    await tester.pumpAndSettle();
    expect(find.byType(ContextMeter), findsNothing);
    expect(find.byType(DetailsPanel), findsNothing);
    await tester.pumpWidget(
      themed(DetailsPanel(chat: chat, daemon: d, onChanges: () {})),
    );
    await tester.pumpAndSettle();
    expect(find.byType(ContextMeter), findsNothing);
    expect(find.text('Context'), findsNothing);
    expect(find.text('Compact'), findsNothing);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('Previous and Next tab go between its pages', (tester) async {
    final d = await _open(tester);
    AppAction act(Act a) =>
        appActions(_context(tester), d).firstWhere((x) => x.act == a);
    await act(Act.nextTab).run();
    await tester.pumpAndSettle();
    expect(d.place, const AssistantPlace(AssistantPage.todo));
    await act(Act.nextTab).run();
    await tester.pumpAndSettle();
    expect(d.place, _schedules);
    await act(Act.nextTab).run();
    await tester.pumpAndSettle();
    expect(d.place, const AssistantPlace(AssistantPage.memory));
    await act(Act.nextTab).run();
    await tester.pumpAndSettle();
    expect(d.place, _today);
    await act(Act.previousTab).run();
    await tester.pumpAndSettle();
    expect(d.place, const AssistantPlace(AssistantPage.memory));
    expect(find.byType(AssistantHeader), findsOne);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a gone session keeps its box, with no Delete: its next '
      'message rolls it', (tester) async {
    final d = await _open(tester);
    d.assistantChat!.apply(
      EventsResponse(
        seq: Int64(1000),
        chatId: assistantChatId,
        status: ChatStatus(sessionGone: true),
      ),
    );
    await tester.pumpAndSettle();
    expect(find.byType(Composer), findsOne);
    expect(find.text('Delete…'), findsNothing);
    expect(
      tester.widget<Transcript>(find.byType(Transcript)).onReply,
      isNotNull,
    );
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('Esc Esc in its box opens no rewind list', (tester) async {
    final d = await _open(tester);
    final chat = d.assistantChat!;
    for (final it in chat.items) {
      it.rewindable = true;
    }
    // What the daemon says of a Claude chat: it could be rewound.
    expect(rewindChoices(chat), isNotEmpty);
    await tester.tap(
      find.descendant(
        of: find.byType(Composer),
        matching: find.byType(EditableText),
      ),
    );
    await tester.pump();
    for (var i = 0; i < 2; i++) {
      await tester.sendKeyEvent(LogicalKeyboardKey.escape);
      await tester.pump(const Duration(milliseconds: 100));
    }
    await tester.pumpAndSettle();
    expect(find.byType(RewindPicker), findsNothing);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('its side chat has no Keep as chat, only hide and end', (
    tester,
  ) async {
    final d = await _open(tester);
    d.assistantChat!.side.value = ChatState('s', assistantHome)
      ..agent = 'claude'
      ..loaded = true;
    await tester.pumpAndSettle();
    expect(find.byType(SideChat), findsOne);
    expect(find.text('Keep as chat'), findsNothing);
    expect(find.byIcon(Icons.open_in_new), findsNothing);
    expect(find.byTooltip('End the side chat'), findsOne);
    await closeView(tester, d);
  }, variant: onMac);
}

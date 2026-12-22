import 'package:fixnum/fixnum.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/chats/chat_looks.dart';
import 'package:nushi/chats/fork_chat.dart';
import 'package:nushi/chats/side_chat.dart';
import 'package:nushi/composer/drafts.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/main.dart';
import 'package:nushi/motion/motion.dart';
import 'package:nushi/settings/settings.dart';

import 'fake_daemon.dart';
import 'harness.dart';

// A side chat the daemon keeps comes back (daemon_side_back.dart): after
// a relaunch, as the chats are listed, and after the daemon's restart,
// once its status names it again; as it was left, with its box.

/// Drafts kept in memory: [kept] as the last launch left them.
final class _Store implements DraftStore {
  new([Map<String, Map<String, Object?>>? kept]) : kept = kept ?? {};
  Map<String, Map<String, Object?>> kept;

  @override
  Future<Map<String, Map<String, Object?>>> load() async => kept;

  @override
  Future<void> save(Map<String, Map<String, Object?>> drafts) async =>
      kept = drafts;

  @override
  bool get textOnly => true;

  @override
  String? keepImage(ImageData image) => null;

  @override
  ImageData? image(String name) => null;
}

/// The daemon with chat c and its side chat `side`, which c's status
/// names when [named]; asked in it, and answered.
FakeDaemon _fake({bool named = true}) {
  final fake = FakeDaemon([
    chat(
      'c',
      'claude',
      'Bakery till totals',
      status: ChatStatus(canFork: true, sideChat: named ? 'side' : ''),
    ),
  ]);
  fake.chatItems['c'] = [userSays('u1', 'Add a total for the loaves.')];
  fake.chatItems['side'] = [
    userSays('u2', 'Why four each?'),
    agentSays('a2', 'The price list has no rye yet.'),
  ];
  if (named) fake.sides['side'] = 'c';
  return fake;
}

/// The daemon after its restart with chat c asleep, so its status names
/// no side chat yet, though it keeps `kept1`, asked in and answered.
FakeDaemon _asleep() {
  final fake = FakeDaemon([
    chat(
      'c',
      'claude',
      'Bakery till totals',
      status: ChatStatus(canFork: true, asleep: true),
    ),
  ]);
  fake.chatItems['c'] = [userSays('u1', 'Add a total for the loaves.')];
  fake.chatItems['kept1'] = [
    userSays('u2', 'Why four each?'),
    agentSays('a2', 'The price list has no rye yet.'),
  ];
  return fake;
}

/// The kept side chat named in chat c's status, as the daemon says it
/// once it's back.
EventsResponse _named(int seq) => EventsResponse(
  chatId: 'c',
  seq: Int64(seq),
  status: ChatStatus(canFork: true, sideChat: 'kept1'),
);

/// The app on [fake] with [store]'s drafts, chat c picked.
Future<Daemon> _launch(
  WidgetTester tester,
  FakeDaemon fake,
  DraftStore store,
) async {
  viewport(tester, const Size(1400, 800));
  final d = await fake.connect(tester, drafts: Drafts(store));
  d.select('c');
  await tester.pumpWidget(NushiApp(daemon: d));
  await tester.pumpAndSettle();
  return d;
}

void main() {
  setUpAll(loadFonts);

  for (final hidden in [false, true]) {
    testWidgets('after a relaunch the side chat comes back '
        '${hidden ? 'hidden' : 'shown'}, with its box', (tester) async {
      chatLooks.value = {'c': KeptLook(sideHidden: hidden)};
      final store = _Store({
        'c': {
          'side': {'text': 'And the croissants?'},
        },
      });
      final d = await _launch(tester, _fake(), store);
      final c = d.chats['c']!;
      final side = c.side.value;
      expect(side?.id, 'side');
      expect(side!.items.map((it) => it.text), contains('Why four each?'));
      expect(side.draft.text.text, 'And the croissants?');
      expect(c.sideHidden.value, hidden);
      expect(find.text('Why four each?'), hidden ? findsNothing : findsOne);
      await tester.pump(Waits.save);
      await closeView(tester, d);
    }, variant: onMac);
  }

  testWidgets('after the daemon restarts, the side chat shows again once '
      'the status names it', (tester) async {
    final fake = _fake();
    final store = _Store();
    final d = await _launch(tester, fake, store);
    final c = d.chats['c']!;
    expect(c.side.value?.id, 'side');
    c.side.value!.draft.text.text = 'And the croissants?';
    await tester.pump(Waits.save);

    // The new daemon hasn't loaded it yet: the chat names none.
    fake.sides.clear();
    fake.chats.first.status = ChatStatus(canFork: true);
    await fake.restart(tester);
    expect(c.side.value, isNull);

    // Its chat reopened, and its side chat with it.
    fake.sides['side'] = 'c';
    fake.emit(
      EventsResponse(
        chatId: 'c',
        seq: Int64(9),
        status: ChatStatus(canFork: true, sideChat: 'side'),
      ),
    );
    await tester.pumpAndSettle();
    final back = c.side.value;
    expect(back?.id, 'side');
    expect(back!.loaded, isTrue);
    expect(back.draft.text.text, 'And the croissants?');
    expect(find.text('The price list has no rye yet.'), findsOne);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a side chat closed with its × doesn’t come back from a '
      'status sent before the ×', (tester) async {
    final fake = _fake()
      ..on(
        (input) =>
            input is ArchiveSideChatRequest ? ArchiveSideChatResponse() : null,
      );
    final d = await _launch(tester, fake, _Store());
    final c = d.chats['c']!;
    await d.archiveSide(c);
    fake.sides.clear();
    await tester.pumpAndSettle();
    expect(c.side.value, isNull);
    fake.emit(
      EventsResponse(
        chatId: 'c',
        seq: Int64(9),
        status: ChatStatus(canFork: true, sideChat: 'side'),
      ),
    );
    await tester.pumpAndSettle();
    expect(c.side.value, isNull);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('the side chat control on a chat asleep after a restart '
      'shows the kept side conversation', (tester) async {
    // The daemon wakes the chat and answers ForkChat with the side chat
    // it kept, its name in the status as it comes back.
    final fake = _asleep();
    fake.on((input) {
      if (input is ArchiveSideChatRequest) return ArchiveSideChatResponse();
      if (input is! ForkChatRequest) return null;
      fake.sides['kept1'] = 'c';
      fake.emit(_named(9));
      return ForkChatResponse(chatId: 'kept1');
    });
    final d = await _launch(tester, fake, _Store());
    final c = d.chats['c']!;
    expect(c.side.value, isNull, reason: 'asleep: no side chat named');
    await toggleSide(tester.element(find.byType(NushiApp)), d, c);
    await tester.pumpAndSettle();
    expect(c.side.value?.id, 'kept1');
    expect(find.text('Why four each?'), findsOne);

    // Its ×, then a status sent before it: it stays closed.
    await d.archiveSide(c);
    fake.sides.clear();
    fake.emit(_named(10));
    await tester.pumpAndSettle();
    expect(c.side.value, isNull);
    await tester.pump(Waits.save);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a side chat named while another shows comes once that one '
      'is closed', (tester) async {
    // A daemon that forked a new side chat beside the kept one (before
    // ForkChat answered the kept one), or a name come while another shows.
    final fake = _asleep()
      ..on(
        (input) =>
            input is ArchiveSideChatRequest ? ArchiveSideChatResponse() : null,
      );
    final d = await _launch(tester, fake, _Store());
    final c = d.chats['c']!;
    await d.openSide(c);
    await tester.pumpAndSettle();
    expect(c.side.value?.id, 'side');
    fake.sides['kept1'] = 'c';
    fake.emit(_named(9));
    await tester.pumpAndSettle();
    expect(c.side.value?.id, 'side', reason: 'the one shown stays');

    await d.archiveSide(c);
    fake.emit(_named(10));
    await tester.pumpAndSettle();
    expect(c.side.value?.id, 'kept1');
    expect(find.text('Why four each?'), findsOne);
    await tester.pump(Waits.save);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('an older daemon names none: a restart ends the side chat, '
      'as before', (tester) async {
    final fake = _fake(named: false);
    final d = await _launch(tester, fake, _Store());
    final c = d.chats['c']!;
    await d.openSide(c);
    await tester.pumpAndSettle();
    expect(c.side.value?.id, 'side');
    fake.sides.clear();
    await fake.restart(tester);
    expect(c.side.value, isNull);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('what a focus chat’s box held goes to no other item’s and no '
      'plain side chat’s, and is back in its own', (tester) async {
    final fake = _fake(named: false)
      ..on(
        (input) =>
            input is ArchiveSideChatRequest ? ArchiveSideChatResponse() : null,
      );
    for (final id in ['rye1', 'oven1', 'rye2', 'oven2']) {
      fake.sides[id] = 'c';
    }
    final store = _Store();
    var d = await _launch(tester, fake, store);
    var c = d.chats['c']!;
    d.showFocus(c, 'rye1', todo: 'todo/rye.md', title: 'To do: Order rye');
    await tester.pumpAndSettle();
    c.side.value!.draft.text.text = 'Ask the mill about';
    await tester.pump(Waits.save);
    await d.archiveSide(c);

    // Another item's, its box left empty long enough to be saved.
    d.showFocus(c, 'oven1', todo: 'todo/oven.md', title: 'To do: Book oven');
    await tester.pumpAndSettle();
    expect(c.side.value!.draft.text.text, isEmpty);
    await tester.pump(Waits.save);
    await d.archiveSide(c);

    // A plain one.
    await d.openSide(c);
    await tester.pumpAndSettle();
    expect(c.side.value!.draft.text.text, isEmpty);
    await tester.pump(Waits.save);
    await d.archiveSide(c);

    // Its own item's, a new chat.
    d.showFocus(c, 'rye2', todo: 'todo/rye.md', title: 'To do: Order rye');
    await tester.pumpAndSettle();
    expect(c.side.value!.draft.text.text, 'Ask the mill about');
    c.side.value!.draft.text.text = 'Ask the mill about the price';
    await tester.pump(Waits.save);
    await closeView(tester, d);

    // A relaunch shows it again before it knows its item, and the box is
    // still that item's once saved again and closed.
    fake.chats.first.status = ChatStatus(canFork: true, sideChat: 'rye2');
    d = await _launch(tester, fake, store);
    c = d.chats['c']!;
    expect(c.side.value!.id, 'rye2');
    expect(c.side.value!.draft.text.text, 'Ask the mill about the price');
    c.side.value!.draft.text.text = 'Ask the mill';
    await tester.pump(Waits.save);
    expect(store.kept['c']!['side'], containsPair('todo', 'todo/rye.md'));
    await d.archiveSide(c);
    d.showFocus(c, 'oven2', todo: 'todo/oven.md', title: 'To do: Book oven');
    await tester.pumpAndSettle();
    expect(c.side.value!.draft.text.text, isEmpty);
    await tester.pump(Waits.save);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('Keep as chat takes the box’s words along: the chat’s next '
      'side chat starts empty', (tester) async {
    final fake = _fake(named: false);
    final store = _Store();
    final d = await _launch(tester, fake, store);
    final c = d.chats['c']!;
    await d.openSide(c);
    await tester.pumpAndSettle();
    c.side.value!.draft.text.text = 'And the croissants?';
    await tester.pump(Waits.save);
    await keepSide(tester.element(find.byType(NushiApp)), d, c);
    await tester.pumpAndSettle();
    expect(d.chats['kept']!.draft.text.text, 'And the croissants?');
    await d.openSide(c);
    await tester.pumpAndSettle();
    expect(c.side.value!.draft.text.text, isEmpty);
    await tester.pump(Waits.save);
    expect(store.kept, {'kept': containsPair('text', 'And the croissants?')});
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('the phone shows no side chat', (tester) async {
    final phone = await startPhone(tester, _fake());
    expect(phone.daemon!.chats['c']!.side.value, isNull);
    expect(find.text('Why four each?'), findsNothing);
    await endPhone(tester, phone);
  });
}

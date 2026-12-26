// Where a chat was read on the phone, scrolled up, as it's opened again
// from the chats: the same line at the same height, whatever came in below
// or however the screen changed meanwhile (ADR 0154).

import 'package:fixnum/fixnum.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/phone/phone.dart';
import 'package:nushi/transcript/items.dart' show ItemView;
import 'package:nushi/transcript/jump_chip.dart';
import 'package:nushi/transcript/transcript.dart';

import 'fake_daemon.dart';
import 'harness.dart';
import 'long_chat.dart';
import 'paged_chat.dart';
import 'transcript_scroll_fixture.dart';

const _title = 'Plan the garden';

/// The phone on a long chat, and what comes in to it.
class _Reading {
  new(this.tester, this.phone, this.fake, this.paged);

  final WidgetTester tester;
  final Phone phone;
  final FakeDaemon fake;
  final PagedChat paged;
  int _seq = 0;

  Future<void> open([String title = _title]) async {
    await tester.tap(find.text(title));
    await tester.pumpAndSettle();
  }

  Future<void> back() async {
    await tester.tap(find.bySemanticsLabel('Back').first);
    await tester.pumpAndSettle();
  }

  /// Up by [screens], as a finger goes.
  Future<void> up(double screens) async {
    final list = tester.getRect(find.byType(SelectionArea));
    for (var i = 0; i < screens * 2; i++) {
      await tester.dragFrom(list.center, Offset(0, list.height / 2));
      await tester.pumpAndSettle();
    }
  }

  /// [it] comes in last.
  void comes(Item it) {
    paged.items.add(it);
    _tell(it, paged.items.length - 1, append: false);
  }

  /// [text] is streamed onto the last item.
  void streams(String text) {
    final last = paged.items.last;
    paged.items.last = last.deepCopy()..text = last.text + text;
    _tell(
      Item(id: last.id, kind: last.kind, text: text),
      paged.items.length - 1,
      append: true,
    );
  }

  /// The agent asks and waits on an answer.
  void waits() {
    paged.chat.status = ChatStatus(busy: true, waiting: true);
    fake.emit(
      EventsResponse(
        chatId: paged.chat.id,
        seq: Int64(++_seq),
        status: paged.chat.status,
      ),
    );
  }

  /// The chat is rewound to before [id].
  void cut(String id) {
    paged.items.removeRange(
      paged.items.indexWhere((it) => it.id == id),
      paged.items.length,
    );
    fake.emit(
      EventsResponse(chatId: paged.chat.id, seq: Int64(++_seq), cut: id),
    );
  }

  void _tell(Item it, int index, {required bool append}) => fake.emit(
    EventsResponse(
      chatId: paged.chat.id,
      seq: Int64(++_seq),
      item: ItemEvent(item: it, index: index, append: append),
    ),
  );

  /// The keyboard over the bottom [height], as the browser reports it.
  Future<void> keyboard(double height) async {
    phone.platform.keyboard.value = height;
    await tester.pumpAndSettle();
  }

  /// The first message or step whose top shows, and how far down the list.
  (String, double) get line {
    final e = firstShownItem(tester);
    final id = (e.widget as ItemView).item.id;
    return (id, down(id)!);
  }

  /// How far down the list [id]'s message or step is, whatever the screen
  /// around the list does; null while it isn't built.
  double? down(String id) {
    final it = find.byWidgetPredicate((w) => w is ItemView && w.item.id == id);
    if (it.evaluate().isEmpty) return null;
    final list = tester.renderObject(find.byType(SelectionArea).first);
    return tester
        .renderObject<RenderBox>(it.first)
        .localToGlobal(Offset.zero, ancestor: list)
        .dy;
  }

  /// Whether the list can be seen, not filling in to where it was.
  bool get seen =>
      _list.evaluate().isNotEmpty &&
      tester
              .widget<Opacity>(
                find
                    .ancestor(of: _list.first, matching: find.byType(Opacity))
                    .first,
              )
              .opacity ==
          1;

  final Finder _list = find.descendant(
    of: find.byType(Transcript),
    matching: find.byType(SingleChildScrollView),
  );

  /// Opens the chat a frame at a time: [id] is [at] down the list in every
  /// frame that shows it, and that is soon.
  Future<void> opensAt(String id, double at) async {
    await tester.tap(find.text(_title));
    var unseen = 0;
    for (var i = 0; i < 60; i++) {
      await tester.pump(const Duration(milliseconds: 16));
      if (!seen) {
        unseen++;
      } else {
        expect(down(id), moreOrLessEquals(at, epsilon: 1), reason: 'frame $i');
      }
    }
    expect(unseen, lessThan(12), reason: 'frames');
    await tester.pumpAndSettle();
    expect(down(id), moreOrLessEquals(at, epsilon: 1));
    expect(find.byType(JumpChip), findsOneWidget);
  }

  /// That the chat shows its latest, following it.
  void atLatest() {
    final p = transcriptScroll(tester);
    expect(p.pixels, p.maxScrollExtent);
    expect(seen, isTrue);
    expect(find.byType(JumpChip), findsNothing);
  }

  void moreTurns() => longChat('n', turns: 3).forEach(comes);

  Iterable<GetChatItemsRequest> get pages => paged.pages;
}

/// The phone with the long chat open; [still], with Reduce Motion on.
Future<_Reading> _read(WidgetTester tester, {bool still = true}) async {
  final paged = PagedChat(
    chat('c', 'claude', _title),
    longChat('c', turns: 40),
  );
  final fake = FakeDaemon([
    paged.chat,
    for (var i = 0; i < 8; i++) chat('o$i', 'claude', 'Other $i', age: i + 1),
  ])..on(paged.answer);
  final phone = await startPhone(tester, fake, still: still);
  final r = _Reading(tester, phone, fake, paged);
  await r.open();
  return r;
}

void main() {
  setUpAll(loadFonts);

  final changes = <String, void Function(_Reading)>{
    'nothing came in': (r) {},
    'three turns came in below': (r) => r.moreTurns(),
    'the last answer went on': (r) {
      for (var i = 0; i < 20; i++) {
        r.streams('\n\nParagraph $i of what the beds need this spring.');
      }
    },
    'a fresh snapshot came with more': (r) {
      r.paged.items.addAll(longChat('n', turns: 3));
      r.phone.daemon!.chats['c']!.stale!();
    },
  };
  for (final MapEntry(key: name, value: change) in changes.entries) {
    testWidgets('read three screens up, it opens at the same line after '
        '$name', (tester) async {
      final r = await _read(tester);
      await r.up(3);
      final (id, at) = r.line;
      final asked = r.pages.length;
      await r.back();
      change(r);
      await tester.pumpAndSettle();
      await r.opensAt(id, at);
      expect(r.pages, hasLength(asked), reason: 'no page of its own');
      await tester.tap(find.byType(JumpChip));
      await tester.pumpAndSettle();
      r.atLatest();
      await endPhone(tester, r.phone);
    });
  }

  testWidgets('with motion too, it opens there with no glide', (tester) async {
    final r = await _read(tester, still: false);
    await r.up(3);
    final (id, at) = r.line;
    await r.back();
    r.moreTurns();
    await tester.pumpAndSettle();
    await r.opensAt(id, at);
    await endPhone(tester, r.phone);
  });

  testWidgets('left with the keyboard up and a draft, it opens at the same '
      'line without the keyboard, the draft in the box', (tester) async {
    final r = await _read(tester);
    await r.up(3);
    await tester.enterText(find.byType(TextField).last, 'And the hedge?');
    await r.keyboard(336);
    final (id, at) = r.line;
    await r.back();
    await r.keyboard(0);
    r.moreTurns();
    await tester.pumpAndSettle();
    await r.opensAt(id, at);
    expect(find.text('And the hedge?'), findsOneWidget);
    await endPhone(tester, r.phone);
  });

  testWidgets('while it is read, the keyboard and what comes in move '
      'nothing', (tester) async {
    final r = await _read(tester);
    await r.up(3);
    final (id, at) = r.line;
    for (final height in [336.0, 0.0]) {
      await r.keyboard(height);
      expect(r.down(id), moreOrLessEquals(at, epsilon: 0.01));
    }
    for (var i = 0; i < 20; i++) {
      r.streams('\n\nParagraph $i of what the beds need this spring.');
      await tester.pump();
      expect(r.down(id), moreOrLessEquals(at, epsilon: 0.01));
    }
    r.moreTurns();
    await tester.pumpAndSettle();
    expect(r.down(id), moreOrLessEquals(at, epsilon: 0.01));
    await endPhone(tester, r.phone);
  });

  testWidgets('left again while it fills in, the place is kept', (
    tester,
  ) async {
    final r = await _read(tester);
    await r.up(6);
    final (id, at) = r.line;
    await r.back();
    r.moreTurns();
    await tester.tap(find.text(_title));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 16));
    expect(r.seen, isFalse);
    await r.back();
    await r.opensAt(id, at);
    await endPhone(tester, r.phone);
  });

  testWidgets('let go for other chats meanwhile, it takes one page for its '
      'place when more came in than it had', (tester) async {
    final r = await _read(tester);
    await r.up(3);
    final (id, at) = r.line;
    await r.back();
    for (var i = 0; i < Daemon.keptChats; i++) {
      await r.open('Other $i');
      await r.back();
    }
    expect(r.phone.daemon!.chats['c']!.items, isEmpty);
    r.paged.items.addAll(longChat('n', turns: 12));
    r.paged.asked.clear();
    await r.open();
    expect(r.down(id), moreOrLessEquals(at, epsilon: 1));
    expect(r.pages.single.through, isNotEmpty);
    await endPhone(tester, r.phone);
  });

  final latest = <String, Future<void> Function(_Reading)>{
    'it needs you': (r) async {
      await r.up(3);
      await r.back();
      r.waits();
    },
    'it was left at its latest': (r) async {
      await r.back();
      r.moreTurns();
    },
    'what was read is gone': (r) async {
      await r.up(3);
      await r.back();
      r.cut(r.phone.daemon!.chats['c']!.items[4].id);
    },
  };
  for (final MapEntry(key: why, value: leave) in latest.entries) {
    testWidgets('it opens at its latest when $why', (tester) async {
      final r = await _read(tester);
      await leave(r);
      await tester.pumpAndSettle();
      await r.open();
      r.atLatest();
      await endPhone(tester, r.phone);
    });
  }
}

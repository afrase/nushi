import 'dart:async';
import 'dart:typed_data';

import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/composer/attached_files.dart';
import 'package:nushi/composer/draft_cards.dart';
import 'package:nushi/composer/draft_strip.dart';
import 'package:nushi/composer/replies.dart' show Reply;
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart' show ImageData;
import 'package:nushi/images/removable.dart';

import 'fake_daemon.dart';
import 'harness.dart';
import 'phone_chat_fixture.dart';
import 'phone_composer_fixture.dart';

// The cards on a phone's draft under a finger: the × has a place of its
// own, a finger's size, and all of the rest is what the card opens.

/// The ×'s own target on [card].
Finder _x(Finder card) =>
    find.descendant(of: card, matching: find.byTooltip('Remove'));

Rect _target(WidgetTester tester, Finder card) => tester.getRect(
  find.ancestor(of: _x(card), matching: find.byType(Pressable)).first,
);

/// That [card]'s × is drawn in the middle of its target, which is a
/// finger's and inside the card, clear of [other].
void _expectApart(WidgetTester tester, Finder card, Rect other) {
  final x = _target(tester, card);
  expect(x.width, greaterThanOrEqualTo(44));
  expect(x.height, greaterThanOrEqualTo(44));
  expect(x.overlaps(other.deflate(0.01)), isFalse, reason: '$x $other');
  final face = tester.getRect(
    find.descendant(of: card, matching: find.byType(CircleAvatar)),
  );
  expect((face.center - x.center).distance, lessThan(0.5));
  final all = tester.getRect(card);
  expect(all.expandToInclude(x), all);
}

/// A photo, whose hash reads all its bytes, as a message's does.
class _Photo extends Fake implements ImageData {
  int reads = 0;

  @override
  String get mimeType => 'image/png';

  @override
  List<int> get data => const [1];

  @override
  // A count for the test alone.
  // ignore: avoid_equals_and_hash_code_on_mutable_classes
  bool operator ==(Object other) => identical(this, other);

  @override
  // A count for the test alone.
  // ignore: avoid_equals_and_hash_code_on_mutable_classes
  int get hashCode {
    reads++;
    return 1;
  }
}

void main() {
  setUpAll(loadFonts);

  testWidgets('a loading picture has a removable phone chip', (tester) async {
    final (phone, _) = await openFern(tester);
    final images = fernState(phone).draft.images;
    final read = Completer<Uint8List>();
    final adding = images.load((show) {
      show();
      return read.future;
    });
    await settled(tester);
    expect(find.text('Image'), findsOne);
    await checkView(tester, find.byType(DraftCards), 'phone_loading_image');
    await tester.tap(_x(find.byType(DraftChip)));
    await settled(tester);
    expect(images.cardCount, 0);
    read.complete(Uint8List(0));
    await adding;
    await endPhone(tester, phone);
  });

  for (final (name, size, scale) in const [
    ('390', Size(390, 844), 1.0),
    ('320 at 2', Size(320, 568), 2.0),
  ]) {
    testWidgets('a picture is named, not drawn, and a tap anywhere but on '
        'its × shows it large: $name', (tester) async {
      final (phone, _) = await openFern(tester, size: size, scale: scale);
      final images = [
        await picture(tester, 64, 64),
        await picture(tester, 24, 96),
        await picture(tester, 160, 60),
      ];
      await attachImages(tester, phone, images);
      expect(find.byType(Image), findsNothing);
      for (var i = 0; i < 3; i++) {
        final label = find.text('Image ${i + 1}');
        final card = find.ancestor(of: label, matching: find.byType(DraftChip));
        await tester.ensureVisible(card);
        await tester.pumpAndSettle();
        _expectApart(tester, card, tester.getRect(label));
        for (final at in [
          tester.getRect(card).centerLeft + const Offset(1, 0),
          _target(tester, card).centerLeft - const Offset(1, 0),
        ]) {
          await tester.tapAt(at);
          await tester.pumpAndSettle();
          expect(find.byType(Image), findsOne, reason: 'picture $i, large');
          await tester.tapAt(const Offset(10, 10));
          await tester.pumpAndSettle();
          expect(find.byType(Image), findsNothing);
          expect(fernState(phone).draft.images.value, images);
        }
      }
      final second = find.ancestor(
        of: find.text('Image 2'),
        matching: find.byType(DraftChip),
      );
      await tester.ensureVisible(second);
      await tester.pumpAndSettle();
      await tester.tap(_x(second));
      await settled(tester);
      expect(fernState(phone).draft.images.value, [images.first, images.last]);
      expect(find.byType(Image), findsNothing, reason: 'none opened');
      await endPhone(tester, phone);
    });

    testWidgets('typing reads no picture, and a reply edited stays where it '
        'is: $name', (tester) async {
      final (phone, _) = await openFern(tester, size: size, scale: scale);
      final draft = fernState(phone).draft;
      final photo = _Photo();
      draft.images.value = [photo];
      await settled(tester);
      expect(find.text('Image'), findsOne);
      await write(tester, 'Water');
      await write(tester, 'Water bed 2');
      expect(photo.reads, 0);
      draft.images.value = const [];
      Reply reply(int i) =>
          (quote: 'Bed $i', text: 'please water bed $i', from: '');
      draft.replies.value = [for (var i = 1; i <= 6; i++) reply(i)];
      await settled(tester);
      final row = Scrollable.of(
        tester.element(find.byType(DraftChip).first),
      ).position..jumpTo(60);
      await settled(tester);
      draft.replies.value = [
        reply(1),
        (quote: 'Bed 2', text: 'please leave bed 2', from: ''),
        ...draft.replies.value.skip(2),
      ];
      await settled(tester);
      expect(row.pixels, 60);
      await endPhone(tester, phone);
    });

    testWidgets('many cards take one row, and one that comes shows: $name', (
      tester,
    ) async {
      final (phone, _) = await openFern(tester, size: size, scale: scale);
      final draft = fernState(phone).draft;
      Reply reply(int i) => (quote: 'Bed $i', text: 'water bed $i', from: '');
      draft.replies.value = [reply(1)];
      await settled(tester);
      final one = tester.getSize(find.byType(DraftCards)).height;
      expect(tester.getSize(find.byType(DraftChip)).height, 44);
      // Two that say the same are two.
      draft.replies.value = [for (var i = 1; i <= 6; i++) reply(i), reply(6)];
      await settled(tester);
      if (scale == 1) {
        final first = find.byType(DraftChip).at(0);
        expect(tester.getSize(first).width, lessThan(210));
        expect(
          tester.getRect(find.byType(DraftChip).at(1)).left -
              tester.getRect(first).right,
          DraftStrip.gap,
        );
      }
      draft.files.value = [
        const AttachedFile(name: 'watering-log.txt', size: 2048),
      ];
      await settled(tester);
      expect(tester.getSize(find.byType(DraftCards)).height, one);
      Rect at(String label) => tester.getRect(
        find.ancestor(of: find.text(label), matching: find.byType(DraftChip)),
      );
      bool shows(String label) =>
          at(label).left >= 0 && at(label).right <= size.width;
      expect(shows('watering-log.txt'), isTrue);
      expect(shows('water bed 1'), isFalse);
      draft.replies.value = [...draft.replies.value, reply(8)];
      await settled(tester);
      expect(shows('water bed 8'), isTrue);
      expect(tester.takeException(), isNull);
      await endPhone(tester, phone);
    });

    testWidgets('a reply is edited from the end of its words, and comes off '
        'only by its ×: $name', (tester) async {
      final (phone, _) = await openFern(tester, size: size, scale: scale);
      final draft = fernState(phone).draft;
      draft.replies.value = [
        (
          quote: 'It’s four lines in nextRun().',
          text: 'Which four, and is there a test for the last of them?',
          from: '',
        ),
      ];
      draft.files.value = [
        const AttachedFile(name: 'watering-log-of-the-ferns.txt', size: 2048),
      ];
      draft.outputs.value = [
        (
          key: 'run',
          command: 'dart test test/timer_test.dart',
          exit: 0,
          lines: 12,
          text: 'All tests passed!',
          run: null,
        ),
      ];
      await settled(tester);
      final reply = find.descendant(
        of: find.byType(DraftCards),
        matching: find.ancestor(
          of: find.textContaining('Which four'),
          matching: find.byType(DraftChip),
        ),
      );
      await tester.ensureVisible(reply);
      await tester.pumpAndSettle();
      final words = tester.getRect(find.textContaining('Which four'));
      _expectApart(tester, reply, words);
      for (final at in [
        words.centerRight - const Offset(1, 0),
        // The very end of what isn't the ×'s.
        _target(tester, reply).centerLeft - const Offset(1, 0),
      ]) {
        await tester.tapAt(at);
        await tester.pumpAndSettle();
        expect(find.text('Save'), findsOne);
        await tester.tap(find.text('Cancel'));
        await tester.pumpAndSettle();
      }
      expect(draft.replies.value, hasLength(1));

      final file = find.descendant(
        of: find.byType(DraftCards),
        matching: find.ancestor(
          of: find.textContaining('watering-log'),
          matching: find.byType(DraftChip),
        ),
      );
      await tester.ensureVisible(file);
      await tester.pumpAndSettle();
      _expectApart(
        tester,
        file,
        tester.getRect(find.textContaining('watering-log')),
      );
      final output = find.descendant(
        of: find.byType(DraftCards),
        matching: find.ancestor(
          of: find.textContaining('dart test'),
          matching: find.byType(Removable),
        ),
      );
      await tester.ensureVisible(output);
      await tester.pumpAndSettle();
      final exit = tester.getRect(find.textContaining('12 lines'));
      _expectApart(tester, output, exit);
      await tester.tapAt(exit.centerRight - const Offset(1, 0));
      await tester.pumpAndSettle();
      expect(find.text('All tests passed!'), findsOne);
      await tester.tap(find.text('Close'));
      await tester.pumpAndSettle();
      expect(draft.outputs.value, hasLength(1));

      await tester.ensureVisible(reply);
      await tester.pumpAndSettle();
      await tester.tap(_x(reply));
      await settled(tester);
      expect(draft.replies.value, isEmpty);
      expect((draft.files.value.length, draft.outputs.value.length), (1, 1));
      expect(find.text('Save'), findsNothing);
      await endPhone(tester, phone);
    });
  }
}

import 'package:flutter/gestures.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/github/github_card.dart';
import 'package:nushi/github/github_items.dart';
import 'package:nushi/main.dart';
import 'package:nushi/markdown/markdown.dart' show openWebOutside;
import 'package:nushi/phone/phone_app.dart';

import 'fake_daemon.dart';
import 'fake_web_views.dart';
import 'harness.dart';

const _url = 'https://github.com/quill-dev/quill/pull/42';
const _title =
    'PR #42 — Keep the list of recent projects in sync across all windows';

FakeDaemon _fake() => FakeDaemon([chat('c', 'claude', 'Recent projects')])
  ..chatItems['c'] = [agentSays('m', 'I sent [$_title]($_url) for review.')];

/// Screen coordinates, including any scaling of an inline widget.
List<Rect> _boxes(String words) {
  final found = find.textRange.ofSubstring(words).evaluate().single;
  final p = found.renderObject;
  final range = found.textRange;
  return [
    for (final box in p.getBoxesForSelection(
      TextSelection(baseOffset: range.start, extentOffset: range.end),
    ))
      MatrixUtils.transformRect(p.getTransformTo(null), box.toRect()),
  ];
}

/// The link used to cover the words on both sides when it wrapped.
List<Rect> _link({required bool wraps}) {
  final lines = _boxes(_title);
  if (wraps) expect(lines.length, greaterThan(1));
  final rest = [..._boxes('I sent'), ..._boxes('for review.')];
  for (final line in lines) {
    expect(rest.any(line.overlaps), isFalse, reason: '$line touches $rest');
  }
  return lines;
}

List<Uri> _browser() {
  fakeWebViews();
  final opened = <Uri>[];
  final was = openWebOutside;
  openWebOutside = (url) async => opened.add(url);
  addTearDown(() => openWebOutside = was);
  return opened;
}

void main() {
  setUpAll(loadFonts);

  for (final MapEntry(key: name, value: screen) in iPhones.entries) {
    testWidgets('a long GitHub link flows with the sentence ($name)', (
      tester,
    ) async {
      final fake = _fake();
      final phone = await startPhone(
        tester,
        fake,
        size: screen.size,
        insets: screen.insets,
        brightness: Brightness.light,
      );
      final opened = _browser();
      phone.opening.value = 'c';
      await tester.pumpAndSettle();
      await render(tester, find.byType(PhoneApp), 'github_words_$name');
      final lines = _link(wraps: name != 'landscape');
      for (final line in lines) {
        await tester.tapAt(line.center);
        await tester.pumpAndSettle();
      }
      expect(opened, List.filled(lines.length, Uri.parse(_url)));
      expect(fake.calls.whereType<GetGitHubItemsRequest>(), isEmpty);
      await endPhone(tester, phone);
    });
  }

  testWidgets('a wrapped GitHub link keeps its menu, hover card and click', (
    tester,
  ) async {
    final fake = _fake()
      ..answer = (request) => switch (request) {
        GetGitHubItemsRequest(:final refs) => GetGitHubItemsResponse(
          items: [
            GitHubItem(
              ref: refs.single,
              title: 'Sync recent projects',
              pull: true,
              state: 'open',
              author: 'maple',
            ),
          ],
        ),
        _ => null,
      };
    final d = await openApp(tester, fake, size: const Size(720, 700));
    final opened = _browser();
    final copied = clipboardCopies(tester);
    final lines = _link(wraps: true);
    await render(tester, find.byType(NushiApp), 'github_words_720');
    final mouse = await addMouse(tester);
    // Right-click the second line without hovering first.
    await tester.tapAt(
      lines.last.center,
      buttons: kSecondaryButton,
      kind: PointerDeviceKind.mouse,
    );
    await tester.pumpAndSettle();
    await tester.tap(find.text('Copy link'));
    await tester.pumpAndSettle();
    expect(copied, [_url]);
    expect(fake.calls.whereType<GetGitHubItemsRequest>(), isEmpty);

    await mouse.moveTo(lines.first.center);
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 450));
    await tester.pump(GitHubItems.gather);
    await tester.pumpAndSettle();
    expect(find.text('Sync recent projects'), findsOneWidget);
    final card = find.byType(GitHubCard);
    expect(card, findsOneWidget);
    expect(tester.getTopLeft(card).dy, greaterThanOrEqualTo(lines.last.bottom));
    expect(opened, isEmpty);
    await render(tester, find.byType(NushiApp), 'github_words_hover');
    // The card stays while the pointer moves down the link.
    await mouse.moveTo(lines.last.center);
    await tester.pump(const Duration(milliseconds: 200));
    expect(card, findsOneWidget);
    await tester.tapAt(lines.last.center, kind: PointerDeviceKind.mouse);
    await tester.pumpAndSettle();
    expect(opened, [Uri.parse(_url)]);
    await closeView(tester, d);
  }, variant: onMac);
}

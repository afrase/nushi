import 'dart:async';

import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/assistant/assistant_header.dart';
import 'package:nushi/assistant/assistant_memory.dart';
import 'package:nushi/controls/plain_tabs.dart';
import 'package:nushi/controls/skeleton.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/main.dart';
import 'package:nushi/settings/settings.dart';

import 'assistant/u2_fakes.dart';
import 'assistant_fixture.dart';
import 'fake_daemon.dart';
import 'harness.dart';

// The assistant's Memory page in its place (beta 2): its tab after
// Schedules, the dreams asked for as any of its pages opens, and the page
// from a daemon at 170 saying why it is empty.

const _memory = AssistantPlace(AssistantPage.memory);

FakeDaemon _fake() =>
    withAssistant(FakeDaemon([chat('c', 'claude', 'Prune the roses')]));

Future<Daemon> _open(
  WidgetTester tester, {
  required Place at,
  FakeDaemon? fake,
  Size size = const Size(1700, 900),
  Brightness? brightness,
  String? bundled,
}) async {
  viewport(tester, size, brightness: brightness);
  final d = await (fake ?? _fake()).connect(tester);
  // A daemon behind the app it can restart into: the app works on.
  if (bundled != null) d.bundled = bundled;
  d
    ..select('c')
    ..go(at);
  await tester.pumpWidget(NushiApp(daemon: d));
  await tester.pumpAndSettle();
  return d;
}

int _listed(FakeDaemon fake) =>
    fake.calls.whereType<ListDreamsRequest>().length;

void main() {
  setUpAll(loadFonts);

  testWidgets('its tab is last, and the tabs before it stay put', (
    tester,
  ) async {
    sidebarHidden.value = true;
    final d = await _open(
      tester,
      at: const AssistantPlace(AssistantPage.schedules),
    );
    Finder tab(String name) => find.descendant(
      of: find.byType(PlainTabs<AssistantPage>),
      matching: find.text(name),
    );
    final today = tester.getRect(tab('Today'));
    final schedules = tester.getRect(tab('Schedules'));
    expect(tester.getRect(tab('Memory')).left, greaterThan(schedules.right));
    await tester.tap(tab('Memory'));
    await tester.pumpAndSettle();
    expect(d.place, _memory);
    expect(find.byType(AssistantMemory), findsOne);
    expect(tester.getRect(tab('Today')), today);
    expect(tester.getRect(tab('Schedules')), schedules);
    expect(tester.getRect(tab('Memory')).left, greaterThan(schedules.right));
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('the narrow menu of pages lists Memory', (tester) async {
    final d = await _open(
      tester,
      at: const AssistantPlace(AssistantPage.today),
      size: const Size(720, 900),
    );
    await tester.tap(find.text('Today'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Memory').last);
    await tester.pumpAndSettle();
    expect(d.place, _memory);
    expect(
      find.descendant(
        of: find.byType(AssistantHeader),
        matching: find.text('Memory'),
      ),
      findsOne,
    );
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('every page asks the dreams once, Schedules too: the Memory '
      "tab's dot shows from any", (tester) async {
    final fake = _fake();
    final d = await _open(
      tester,
      at: const AssistantPlace(AssistantPage.schedules),
      fake: fake,
    );
    expect(_listed(fake), 1);
    expect(d.dreams.value, isNotNull);
    d.go(_memory);
    await tester.pumpAndSettle();
    expect(_listed(fake), 1);
    d.go(const AssistantPlace(AssistantPage.today));
    await tester.pumpAndSettle();
    expect(_listed(fake), 1);
    // From then on each schedules event lists them again.
    fake.sendSchedulesChanged();
    await tester.pumpAndSettle();
    expect(_listed(fake), 2);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('skeletons until the dreams are listed', (tester) async {
    final fake = _fake()
      ..on(
        (input) => input is ListDreamsRequest
            ? Completer<ListDreamsResponse>().future
            : null,
      );
    final d = await _open(tester, at: _memory, fake: fake);
    await pickLastDream(tester);
    expect(find.byType(Skeleton), findsWidgets);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a daemon at 170: Memory says why it is empty', (tester) async {
    final fake = _fake()..api = assistantBeta2Api - 1;
    final d = await _open(tester, at: _memory, fake: fake, bundled: '7-2000');
    expect(d.blocked, isFalse);
    expect(find.byType(AssistantMemory), findsNothing);
    expect(find.text(assistantBeta2Why), findsOne);
    expect(_listed(fake), 0);
    await closeView(tester, d);
  }, variant: onMac);

  group('renders', () {
    for (final b in renderThemes) {
      for (final width in [1700.0, 720.0]) {
        final w = width.toInt();
        renderTest('Memory, $w wide, ${b.name}', (tester) async {
          final d = await _open(
            tester,
            at: _memory,
            size: Size(width, 900),
            brightness: b,
          );
          await render(
            tester,
            find.byType(NushiApp),
            'assistant_memory_tab_${w}_${b.name}',
          );
          await closeView(tester, d);
        }, variant: onMac);
      }
    }
  });
}

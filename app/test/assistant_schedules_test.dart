import 'dart:async';

import 'package:flutter/rendering.dart' show RenderParagraph;
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/assistant/assistant_schedules.dart';
import 'package:nushi/controls/controls.dart';
import 'package:nushi/controls/skeleton.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/files/files_pane.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/main.dart';
import 'package:nushi/motion/motion.dart';
import 'package:nushi/motion/spinner.dart';
import 'package:nushi/settings/settings.dart';

import 'assistant_fixture.dart';
import 'fake_daemon.dart';
import 'harness.dart';

// The assistant's Schedules page (ADR 0168): its table of schedules,
// each row's words for every outcome, its switch and Run now, and the
// row that opens its file.

const _schedules = AssistantPlace(AssistantPage.schedules);

/// Chat c and the assistant on, its schedules in every state.
FakeDaemon _fake() =>
    withAssistant(FakeDaemon([chat('c', 'claude', 'Prune the roses')]));

/// The window at [size] on the Schedules page.
Future<Daemon> _open(
  WidgetTester tester, {
  Size size = const Size(1700, 900),
  Brightness? brightness,
  FakeDaemon? fake,
  bool settle = true,
}) async {
  viewport(tester, size, brightness: brightness);
  final d = await (fake ?? _fake()).connect(tester);
  d
    // An older daemon's own build, so the app asks for no restart.
    ..bundled = '7-2000'
    ..select('c')
    ..go(_schedules);
  await tester.pumpWidget(NushiApp(daemon: d));
  if (settle) await tester.pumpAndSettle();
  return d;
}

/// The row of the schedule named [name].
Finder _row(String name) => find.ancestor(
  of: find.text(name),
  matching: find.byWidgetPredicate((w) => w is Tap),
);

/// [text] within the row of [name].
Finder _inRow(String name, String text) =>
    find.descendant(of: _row(name).first, matching: find.text(text));

/// The Button of the row of [name].
Finder _button(String name) =>
    find.descendant(of: _row(name).first, matching: find.byType(Button));

/// The row of [name]'s button's press, or null while it's disabled.
Object? _pressOf(WidgetTester tester, String name) =>
    tester.widget<Button>(_button(name)).onPressed;

/// The row of [name]'s switch.
Finder _switch(String name) =>
    find.descendant(of: _row(name).first, matching: find.byType(Toggle));

void main() {
  setUpAll(loadFonts);

  testWidgets('a row per schedule, each run in its words', (tester) async {
    final d = await _open(tester);
    for (final h in ['Name', 'When', 'Last run', 'Next run', 'On']) {
      expect(find.text(h), findsOne);
    }
    expect(find.text(schedulesLead), findsOne);
    expect(find.text(schedulesFoot), findsOne);
    // Done, with the dream's next slot tonight.
    expect(_inRow('Memory consolidation', 'Thu 05:59'), findsOne);
    expect(_inRow('Memory consolidation', 'Tonight 03:00'), findsOne);
    // Off, never run.
    expect(_inRow('Friday wrap-up', 'Not run yet'), findsOne);
    expect(_inRow('Friday wrap-up', 'Off'), findsOne);
    // Running, its next slot a window.
    expect(_inRow('Morning prep', 'Running 4 min'), findsOne);
    expect(_inRow('Morning prep', 'Tomorrow 08:00 to 10:00'), findsOne);
    // Quiet, and late if missed.
    expect(_inRow('Rain check', 'Thu 09:59, stayed quiet'), findsOne);
    expect(_inRow('Rain check', 'Runs late if missed'), findsOne);
    expect(find.text('Runs late if missed'), findsOne);
    // Missed, with why, and Run now beside it.
    expect(_inRow('Seed order', 'Missed 07:00: the Mac was asleep'), findsOne);
    expect(_pressOf(tester, 'Seed order'), isNotNull);
    // Waiting on the user.
    expect(_inRow('Shed key', 'Waiting for you'), findsOne);
    await closeView(tester, d);
  }, variant: onMac);

  for (final width in const [1700.0, 720.0]) {
    testWidgets('Dream now: Dreaming in its Last run, its words whole '
        'beside its spinner, ${width.toInt()}', (tester) async {
      final fake = _fake();
      final d = await _open(tester, fake: fake, size: Size(width, 900));
      final at = tester.getRect(_button('Memory consolidation'));
      await tester.tap(_button('Memory consolidation'));
      await tester.pumpAndSettle();
      expect(fake.runsNow.single.file, 'dream.md');
      expect(
        tester.getRect(_button('Memory consolidation')),
        at,
        reason: 'kept its size',
      );
      expect(_inRow('Memory consolidation', 'Consolidating'), findsOne);
      expect(_inRow('Memory consolidation', 'Running'), findsNothing);
      expect(
        find.descendant(
          of: _button('Memory consolidation'),
          matching: find.byType(Spinner),
        ),
        findsOne,
      );
      expect(
        shownLabel(tester, _button('Memory consolidation')),
        'Consolidating…',
      );
      final words = tester.renderObject<RenderParagraph>(
        _inRow('Memory consolidation', 'Consolidating…'),
      );
      expect(words.didExceedMaxLines, isFalse, reason: 'not cut');
      await closeView(tester, d);
    }, variant: onMac);
  }

  testWidgets('Run now: its spinner on itself, Running in Last run, and it '
      'stays where it is', (tester) async {
    final fake = _fake();
    final d = await _open(tester, fake: fake);
    // A run going now: no press, spinning, held pressed at full strength,
    // not faded as a button whose file doesn't read.
    expect(_pressOf(tester, 'Morning prep'), isNull);
    Finder faded(String name) =>
        find.descendant(of: _button(name), matching: find.byType(Opacity));
    expect(faded('Morning prep'), findsNothing);
    expect(shownLabel(tester, _button('Morning prep')), 'Running…');
    expect(faded('Garden log'), findsOne);
    expect(
      find.descendant(
        of: _button('Morning prep'),
        matching: find.byType(Spinner),
      ),
      findsOne,
    );
    final at = tester.getRect(_button('Seed order'));
    final switchAt = tester.getRect(_switch('Seed order'));
    expect(
      find.descendant(
        of: _button('Seed order'),
        matching: find.byType(Spinner),
      ),
      findsNothing,
    );
    await tester.tap(_button('Seed order'));
    await tester.pumpAndSettle();
    expect(fake.runsNow.single.file, 'seed-order.md');
    expect(_inRow('Seed order', 'Running'), findsOne);
    expect(_pressOf(tester, 'Seed order'), isNull);
    expect(shownLabel(tester, _button('Seed order')), 'Running…');
    expect(faded('Seed order'), findsNothing);
    expect(
      find.descendant(
        of: _button('Seed order'),
        matching: find.byType(Spinner),
      ),
      findsOne,
    );
    expect(tester.getRect(_button('Seed order')), at);
    expect(tester.getRect(_switch('Seed order')), switchAt);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('Memory consolidation and its button words show whole at '
      'every width, running too', (tester) async {
    final d = await _open(tester);
    await tester.tap(_button('Memory consolidation'));
    await tester.pumpAndSettle();
    for (var w = 1300.0; w >= 640; w -= 2) {
      viewport(tester, Size(w, 900));
      await tester.pump();
      final name = tester.renderObject<RenderParagraph>(
        _inRow('Memory consolidation', 'Memory consolidation'),
      );
      expect(name.didExceedMaxLines, isFalse, reason: 'name cut at $w');
      for (final row in ['Memory consolidation', 'Morning prep']) {
        final words = tester.renderObject<RenderParagraph>(
          find.descendant(of: _button(row), matching: find.byType(RichText)),
        );
        expect(words.didExceedMaxLines, isFalse, reason: '$row cut at $w');
      }
    }
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('the dream’s row has Dream now', (tester) async {
    final fake = _fake();
    final d = await _open(tester, fake: fake);
    expect(_inRow('Memory consolidation', 'Consolidate now'), findsOne);
    expect(find.text('Consolidate now'), findsOne);
    await tester.tap(_button('Memory consolidation'));
    await tester.pumpAndSettle();
    expect(fake.runsNow.single.file, 'dream.md');
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('the switch turns a schedule on and shows it', (tester) async {
    final fake = _fake();
    final d = await _open(tester, fake: fake);
    expect(tester.widget<Toggle>(_switch('Friday wrap-up')).value, isFalse);
    await tester.tap(_switch('Friday wrap-up'));
    await tester.pumpAndSettle();
    final asked = fake.schedulesSetOn.single;
    expect((asked.file, asked.on), ('friday-wrap-up.md', true));
    expect(tester.widget<Toggle>(_switch('Friday wrap-up')).value, isTrue);
    // No file opened: the switch isn't the row's press.
    expect(find.byType(FilesPane), findsNothing);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a file that doesn’t read: its error in When, its switch and '
      'Run now disabled, saying why', (tester) async {
    final d = await _open(tester);
    final error = find.textContaining("Can't read schedules/garden-log.md");
    expect(
      find.descendant(of: _row('Garden log').first, matching: error),
      findsOne,
    );
    expect(_inRow('Garden log', 'None'), findsOne);
    expect(tester.widget<Toggle>(_switch('Garden log')).onChanged, isNull);
    final why = find.byWidgetPredicate(
      (w) => w is Tooltip && w.message == 'Fix its file first',
    );
    expect(find.ancestor(of: _switch('Garden log'), matching: why), findsOne);
    expect(
      find.ancestor(of: _switch('Rain check'), matching: why),
      findsNothing,
    );
    expect(_pressOf(tester, 'Garden log'), isNull);
    expect(
      tester.widget<Button>(_button('Garden log')).tooltip,
      'Fix its file first',
    );
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a row’s press opens its file in the Files pane, from a daemon '
      'without its sheet', (tester) async {
    final d = await _open(tester, fake: _fake()..beforeBeta2());
    expect(find.byType(FilesPane), findsNothing);
    await tester.tap(find.text('Rain check'));
    await tester.pumpAndSettle();
    expect(find.byType(FilesPane), findsOne);
    expect(d.assistantChat!.files.shown.value?.path, 'schedules/rain-check.md');
    // Still on Schedules, the pane beside it.
    expect(d.place, _schedules);
    expect(find.byType(AssistantSchedules), findsOne);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a once a day schedule skipped today: its row says why, and '
      'its next run is tomorrow’s', (tester) async {
    final d = await _open(tester, fake: shedKeySkippedToday(_fake()));
    expect(_inRow('Shed key', 'Once a day'), findsOne);
    expect(_inRow('Shed key', 'Skipped 11:00: already ran at 07:12'), findsOne);
    expect(_inRow('Shed key', 'Tomorrow 11:00'), findsOne);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('skeleton rows until the daemon lists them', (tester) async {
    final fake = _fake();
    final listed = Completer<ListSchedulesResponse>();
    fake.on((i) => i is ListSchedulesRequest ? listed.future : null);
    final d = await _open(tester, fake: fake, settle: false);
    await tester.pump(Waits.loading * 2);
    expect(find.byType(Skeleton), findsWidgets);
    expect(find.text('Memory consolidation'), findsNothing);
    expect(find.text(schedulesLead), findsOne);
    listed.complete(ListSchedulesResponse(schedules: fake.schedules));
    await tester.pumpAndSettle();
    expect(find.byType(Skeleton), findsNothing);
    expect(find.text('Memory consolidation'), findsOne);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('no schedules: says so', (tester) async {
    final fake = _fake()..schedules = [];
    final d = await _open(tester, fake: fake);
    expect(find.text('No schedules'), findsOne);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('narrow, each schedule a block, its controls in one place', (
    tester,
  ) async {
    final fake = _fake();
    final d = await _open(tester, fake: fake, size: const Size(720, 900));
    expect(find.text('Last run'), findsWidgets);
    expect(find.text('On'), findsNothing);
    expect(_inRow('Seed order', 'Missed 07:00: the Mac was asleep'), findsOne);
    // The switches line up whatever the button beside them says.
    expect(
      tester.getRect(_switch('Memory consolidation')).left,
      tester.getRect(_switch('Seed order')).left,
    );
    expect(
      tester.getRect(_switch('Morning prep')).left,
      tester.getRect(_switch('Seed order')).left,
    );
    final at = tester.getRect(_button('Seed order'));
    await tester.tap(_button('Seed order'));
    await tester.pumpAndSettle();
    expect(fake.runsNow.single.file, 'seed-order.md');
    expect(tester.getRect(_button('Seed order')), at);
    expectTextInside(tester, 720);
    await closeView(tester, d);
  }, variant: onMac);

  for (final b in Brightness.values) {
    testWidgets('the page, ${b.name}', (tester) async {
      sidebarHidden.value = true;
      final d = await _open(tester, size: const Size(1200, 640), brightness: b);
      await expectLater(
        find.byType(AssistantSchedules),
        matchesGoldenFile('goldens/assistant_schedules_${b.name}.png'),
      );
      await closeView(tester, d);
    }, variant: onMac);
  }

  group('renders', () {
    for (final b in renderThemes) {
      for (final width in [1700.0, 720.0]) {
        renderTest('Schedules with a slot skipped today, '
            '${width.toInt()} wide, ${b.name}', (tester) async {
          sidebarHidden.value = true;
          final d = await _open(
            tester,
            fake: shedKeySkippedToday(_fake()),
            size: Size(width, 900),
            brightness: b,
          );
          // Narrow, its row is below the fold.
          await tester.ensureVisible(_row('Shed key').first);
          await tester.pumpAndSettle();
          expectTextInside(tester, width);
          await render(
            tester,
            find.byType(NushiApp),
            'assistant_schedules_skipped_${width.toInt()}_${b.name}',
          );
          await closeView(tester, d);
        }, variant: onMac);

        // Memory consolidation running beside Morning prep's run: each
        // button says what it does, its words whole.
        renderTest('Schedules, consolidation running, ${width.toInt()} '
            'wide, ${b.name}', (tester) async {
          sidebarHidden.value = true;
          final d = await _open(tester, size: Size(width, 900), brightness: b);
          await tester.tap(_button('Memory consolidation'));
          await tester.pumpAndSettle();
          for (final row in ['Memory consolidation', 'Morning prep']) {
            final words = tester.renderObject<RenderParagraph>(
              find.descendant(
                of: _button(row),
                matching: find.byType(RichText),
              ),
            );
            expect(words.didExceedMaxLines, isFalse, reason: row);
          }
          expectTextInside(tester, width);
          await render(
            tester,
            find.byType(NushiApp),
            'assistant_schedules_consolidating_${width.toInt()}_${b.name}',
          );
          await closeView(tester, d);
        }, variant: onMac);

        for (final hidden in [false, true]) {
          final w = width.toInt();
          final side = hidden ? 'hidden' : 'sidebar';
          renderTest('Schedules, $w wide, sidebar $side, ${b.name}', (
            tester,
          ) async {
            sidebarHidden.value = hidden;
            final d = await _open(
              tester,
              size: Size(width, 900),
              brightness: b,
            );
            expect(find.byType(AssistantSchedules), findsOne);
            await render(
              tester,
              find.byType(NushiApp),
              'assistant_schedules_${w}_${side}_${b.name}',
            );
            await closeView(tester, d);
          }, variant: onMac);
        }
      }
    }
  });
}

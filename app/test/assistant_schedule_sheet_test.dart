import 'dart:async';

import 'package:connectrpc/connect.dart';
import 'package:fixnum/fixnum.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/assistant/assistant_schedules.dart';
import 'package:nushi/assistant/dream_card.dart' show DreamCard;
import 'package:nushi/assistant/dream_sheet_parts.dart';
import 'package:nushi/assistant/schedule_form.dart';
import 'package:nushi/assistant/schedule_sheet.dart';
import 'package:nushi/assistant/schedule_stop.dart';
import 'package:nushi/assistant/schedule_text.dart';
import 'package:nushi/controls/controls.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/files/files_pane.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/main.dart';
import 'package:nushi/motion/motion.dart';
import 'package:nushi/motion/spinner.dart';
import 'package:nushi/settings/settings.dart';
import 'package:nushi/theme/theme.dart';

import 'assistant/u3_fakes.dart';
import 'assistant_fixture.dart';
import 'fake_daemon.dart';
import 'harness.dart';

// A schedule's sheet on the Schedules page (spec 10.4, ADR 0168): opened
// from its row, its fields filled from the row and its file, the when
// read as typed, Save, Delete… and a file that doesn't read.

const _schedules = AssistantPlace(AssistantPage.schedules);

/// Chat c and the assistant on, its schedules in every state, each with
/// its file, the daemon reading whens.
FakeDaemon _fake() =>
    withAssistant(FakeDaemon([chat('c', 'claude', 'Prune the roses')]))
      ..scheduleFiles()
      ..readsWhens();

/// The window at [size] on the Schedules page, the sheet of [open] shown
/// when given.
Future<Daemon> _open(
  WidgetTester tester, {
  Size size = const Size(1700, 900),
  Brightness? brightness,
  FakeDaemon? fake,
  String? open,
}) async {
  viewport(tester, size, brightness: brightness);
  final d = await (fake ?? _fake()).connect(tester);
  d
    // An older daemon's own build, so the app asks for no restart.
    ..bundled = '7-2000'
    ..select('c')
    ..go(_schedules);
  await tester.pumpWidget(NushiApp(daemon: d));
  await tester.pumpAndSettle();
  if (open != null) {
    await tester.tap(_rowNamed(open));
    await tester.pumpAndSettle();
  }
  return d;
}

/// The table's row of the schedule named [name].
Finder _rowNamed(String name) => find
    .ancestor(
      of: find.text(name),
      matching: find.byWidgetPredicate((w) => w is Tap),
    )
    .first;

/// [of] within the sheet.
Finder _inSheet(Finder of) =>
    find.descendant(of: find.byType(ScheduleSheet), matching: of);

/// The sheet's field keyed [key].
Finder _field(String key) => find.byKey(ValueKey(key));

/// What the sheet's field keyed [key] holds.
String _text(WidgetTester tester, String key) =>
    tester.widget<TextField>(_field(key)).controller!.text;

/// The sheet's Run late if missed and Once a day switches.
Finder get _lateToggle =>
    find.descendant(of: _field('schedule-late'), matching: find.byType(Toggle));
Finder get _onceToggle =>
    find.descendant(of: _field('schedule-once'), matching: find.byType(Toggle));

/// The sheet's Save.
Finder get _save => _inSheet(buttonLabeled('Save'));

/// Save's press, or null while it's disabled.
Object? _saveOn(WidgetTester tester) => tester.widget<Button>(_save).onPressed;

/// Holds the fake's [T] call until the returned gate completes, then
/// answers it as the fake does.
Completer<void> _hold<T>(FakeDaemon fake) {
  final gate = Completer<void>();
  fake.on(
    (i) => i is T ? gate.future.then((_) => fake.answerAssistant(i)) : null,
  );
  return gate;
}

/// [button] while its call runs: its own [label] kept, a spinner on it,
/// where it was ([at]) (ADR 0153).
void _expectRunning(WidgetTester tester, Finder button, String label, Rect at) {
  expect(shownLabel(tester, button), label);
  final spinner = find.descendant(of: button, matching: find.byType(Spinner));
  expect(spinner, findsOne);
  // Beside its words, not over them in their place.
  expect(
    tester.getRect(spinner).right,
    lessThanOrEqualTo(
      tester
          .getRect(find.descendant(of: button, matching: find.text(label)))
          .left,
    ),
  );
  expect(tester.getRect(button), at);
}

void main() {
  setUpAll(loadFonts);

  testWidgets('a row opens its sheet beside the table, × closes it', (
    tester,
  ) async {
    final d = await _open(tester);
    expect(find.byType(ScheduleSheet), findsNothing);
    final table = tester.getRect(find.text(schedulesFoot));
    await tester.tap(_rowNamed('Morning prep'));
    await tester.pumpAndSettle();
    expect(find.byType(ScheduleSheet), findsOne);
    // At the page's right, the table still shown; no file opened.
    final sheet = tester.getRect(find.byType(ScheduleSheet));
    expect(sheet.width, scheduleSheetWidth);
    expect(sheet.left, greaterThan(table.left));
    expect(find.text(schedulesFoot), findsOne);
    expect(find.byType(FilesPane), findsNothing);
    final row = tester.widget<Tap>(_rowNamed('Morning prep'));
    expect(row.selected, isTrue);
    // Another row's press shows its sheet in its place.
    await tester.tap(_rowNamed('Rain check'));
    await tester.pumpAndSettle();
    expect(_text(tester, 'schedule-name'), 'Rain check');
    expect(tester.widget<Tap>(_rowNamed('Morning prep')).selected, isFalse);
    await tester.tap(find.byTooltip('Close'));
    await tester.pumpAndSettle();
    expect(find.byType(ScheduleSheet), findsNothing);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('typed edits: × and another row ask before they go', (
    tester,
  ) async {
    final fake = _fake();
    final d = await _open(tester, fake: fake, open: 'Morning prep');
    await tester.enterText(_field('schedule-task'), 'Also check the forum.');
    await tester.pump();
    final question = find.text(discardQuestion('Morning prep'));
    // Kept: the sheet stays with what was typed.
    await tester.tap(find.byTooltip('Close'));
    await tester.pumpAndSettle();
    expect(question, findsOne);
    expect(find.text(discardNote), findsOne);
    await tester.tap(buttonLabeled('Cancel'));
    await tester.pumpAndSettle();
    expect(_text(tester, 'schedule-task'), 'Also check the forum.');
    await tester.tap(_rowNamed('Rain check'));
    await tester.pumpAndSettle();
    expect(question, findsOne);
    await tester.tap(buttonLabeled('Cancel'));
    await tester.pumpAndSettle();
    expect(_text(tester, 'schedule-name'), 'Morning prep');
    expect(_text(tester, 'schedule-task'), 'Also check the forum.');
    // Discarded: the other row's sheet, nothing written.
    await tester.tap(_rowNamed('Rain check'));
    await tester.pumpAndSettle();
    await tester.tap(buttonLabeled('Discard'));
    await tester.pumpAndSettle();
    expect(_text(tester, 'schedule-name'), 'Rain check');
    // Back on Morning prep, its file's task, and no question to close.
    await tester.tap(_rowNamed('Morning prep'));
    await tester.pumpAndSettle();
    expect(question, findsNothing);
    expect(_text(tester, 'schedule-task'), isNot('Also check the forum.'));
    await tester.tap(find.byTooltip('Close'));
    await tester.pumpAndSettle();
    expect(find.byType(ScheduleSheet), findsNothing);
    expect(
      fake.asked<SaveScheduleRequest>().where((r) => !r.checkOnly),
      isEmpty,
    );
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('narrow, typed edits: the back arrow asks too', (tester) async {
    final d = await _open(
      tester,
      size: const Size(720, 900),
      open: 'Morning prep',
    );
    await tester.enterText(_field('schedule-task'), 'Also check the forum.');
    await tester.pump();
    await tester.tap(find.byTooltip('Back to Schedules'));
    await tester.pumpAndSettle();
    await tester.tap(buttonLabeled('Discard'));
    await tester.pumpAndSettle();
    expect(find.byType(ScheduleSheet), findsNothing);
    expect(find.text(schedulesFoot), findsOne);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('narrow, the sheet covers the table, its back arrow returns', (
    tester,
  ) async {
    final d = await _open(
      tester,
      size: const Size(720, 900),
      open: 'Morning prep',
    );
    expect(find.byType(ScheduleSheet), findsOne);
    expect(find.text(schedulesFoot), findsNothing);
    expect(find.byTooltip('Close'), findsNothing);
    expectTextInside(tester, 720);
    await tester.tap(find.byTooltip('Back to Schedules'));
    await tester.pumpAndSettle();
    expect(find.byType(ScheduleSheet), findsNothing);
    expect(find.text(schedulesFoot), findsOne);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('the row’s Run now and switch still work with the sheet open', (
    tester,
  ) async {
    final fake = _fake();
    final d = await _open(tester, fake: fake, open: 'Friday wrap-up');
    final runNow = find.descendant(
      of: _rowNamed('Seed order'),
      matching: find.byType(Button),
    );
    await tester.tap(runNow);
    await tester.pumpAndSettle();
    expect(fake.runsNow.single.file, 'seed-order.md');
    await tester.tap(
      find.descendant(
        of: _rowNamed('Seed order'),
        matching: find.byType(Toggle),
      ),
    );
    await tester.pumpAndSettle();
    expect(fake.schedulesSetOn.single.file, 'seed-order.md');
    // Neither press opened that row's sheet.
    expect(_text(tester, 'schedule-name'), 'Friday wrap-up');
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('its fields hold the row and its file’s task', (tester) async {
    final d = await _open(tester, open: 'Rain check');
    expect(_text(tester, 'schedule-name'), 'Rain check');
    expect(_text(tester, 'schedule-when'), 'daily every 3h 06:00-21:00');
    expect(
      _text(tester, 'schedule-task'),
      'Check the rain gauge log for anything odd.',
    );
    expect(
      _inSheet(find.text('Daily, every 3 hours from 06:00 to 21:00')),
      findsOne,
    );
    expect(tester.widget<Toggle>(_lateToggle).value, isTrue);
    expect(_inSheet(find.text(lateNote)), findsOne);
    expect(_inSheet(find.textContaining('Added ')), findsOne);
    expect(_inSheet(find.text('Thu 09:59, stayed quiet')), findsOne);
    expect(_inSheet(find.text('Today 13:00')), findsOne);
    // Nothing changed: Save says so.
    expect(_saveOn(tester), isNull);
    expect(tester.widget<Button>(_save).tooltip, 'Nothing changed yet.');
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('the when read as typed; one that doesn’t read blocks Save '
      'with its words', (tester) async {
    final fake = _fake();
    final d = await _open(tester, fake: fake, open: 'Friday wrap-up');
    await tester.enterText(_field('schedule-when'), 'daily 06:30');
    await tester.pumpAndSettle();
    expect(_inSheet(find.text('Daily at 06:30')), findsOne);
    final check = fake.asked<SaveScheduleRequest>().last;
    expect((check.checkOnly, check.when), (true, 'daily 06:30'));
    expect(_saveOn(tester), isNotNull);
    await tester.enterText(_field('schedule-when'), 'daily 6am');
    await tester.pumpAndSettle();
    final words = _inSheet(find.text("'6am' is not a time like 05:00."));
    expect(words, findsOne);
    final t = NushiTheme.of(tester.element(words)).t;
    expect(tester.widget<Text>(words).style!.color, t.crashed);
    expect(_saveOn(tester), isNull);
    expect(tester.widget<Button>(_save).tooltip, 'Fix the when first.');
    // Nothing written.
    expect(
      fake.asked<SaveScheduleRequest>().where((r) => !r.checkOnly),
      isEmpty,
    );
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('Save writes the fields, keeps its label, says Saved until '
      'the next edit', (tester) async {
    final fake = _fake();
    final d = await _open(tester, fake: fake, open: 'Friday wrap-up');
    await tester.enterText(_field('schedule-name'), 'Week in review');
    await tester.enterText(
      _field('schedule-task'),
      'Sum up the week in three lines.',
    );
    await tester.pump();
    expect(find.text('Saved'), findsNothing);
    final at = tester.getRect(_save);
    await tester.tap(_save);
    await tester.pumpAndSettle();
    final saved = fake
        .asked<SaveScheduleRequest>()
        .where((r) => !r.checkOnly)
        .single;
    expect(
      (saved.file, saved.name, saved.when, saved.task, saved.on, saved.late),
      (
        'friday-wrap-up.md',
        'Week in review',
        'fri 16:00',
        'Sum up the week in three lines.',
        false,
        false,
      ),
    );
    expect(shownLabel(tester, _save), 'Save');
    expect(tester.getRect(_save), at);
    expect(_inSheet(find.text('Saved')), findsOne);
    // The row took the new name; the file reads back as saved.
    expect(_inSheet(find.text('Week in review')), findsWidgets);
    expect(
      ScheduleText.of(
        String.fromCharCodes(fake.files['schedules/friday-wrap-up.md']!),
      ).task,
      'Sum up the week in three lines.',
    );
    expect(_saveOn(tester), isNull);
    await tester.enterText(_field('schedule-task'), 'Sum up the week.');
    await tester.pump();
    expect(find.text('Saved'), findsNothing);
    expect(_saveOn(tester), isNotNull);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('Run late if missed writes at once, as On does, and leaves '
      'typed edits for Save', (tester) async {
    final fake = _fake();
    final d = await _open(tester, fake: fake, open: 'Friday wrap-up');
    final task = _text(tester, 'schedule-task');
    await tester.enterText(_field('schedule-name'), 'Week in review');
    await tester.pump();
    await tester.tap(_lateToggle);
    await tester.pumpAndSettle();
    final saved = fake
        .asked<SaveScheduleRequest>()
        .where((r) => !r.checkOnly)
        .single;
    // The file's own name and task, the switch's new late.
    expect(
      (saved.name, saved.when, saved.task, saved.late),
      ('Friday wrap-up', 'fri 16:00', task, true),
    );
    expect(tester.widget<Toggle>(_lateToggle).value, isTrue);
    expect(
      ScheduleText.of(
        String.fromCharCodes(fake.files['schedules/friday-wrap-up.md']!),
      ).late,
      isTrue,
    );
    // The name typed still waits for Save.
    expect(_text(tester, 'schedule-name'), 'Week in review');
    expect(_saveOn(tester), isNotNull);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('Once a day writes at once, as Run late if missed does', (
    tester,
  ) async {
    final fake = _fake();
    final d = await _open(tester, fake: fake, open: 'Friday wrap-up');
    expect(_inSheet(find.text('Once a day')), findsOne);
    expect(_inSheet(find.text(onceNote)), findsOne);
    expect(tester.widget<Toggle>(_onceToggle).value, isFalse);
    await tester.tap(_onceToggle);
    await tester.pumpAndSettle();
    final saved = fake
        .asked<SaveScheduleRequest>()
        .where((r) => !r.checkOnly)
        .single;
    expect(
      (saved.name, saved.late, saved.hasOnceADay(), saved.onceADay),
      ('Friday wrap-up', false, true, true),
    );
    // Its effect: the switch on, the file's line written.
    expect(tester.widget<Toggle>(_onceToggle).value, isTrue);
    expect(tester.widget<Toggle>(_lateToggle).value, isFalse);
    expect(
      ScheduleText.of(
        String.fromCharCodes(fake.files['schedules/friday-wrap-up.md']!),
      ).onceADay,
      isTrue,
    );
    // Run late if missed keeps it.
    await tester.tap(_lateToggle);
    await tester.pumpAndSettle();
    final again = fake
        .asked<SaveScheduleRequest>()
        .where((r) => !r.checkOnly)
        .last;
    expect((again.late, again.onceADay), (true, true));
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('Once a day from a daemon older than the line: off, saying '
      'why', (tester) async {
    final fake = _fake()..api = onceADayApi - 1;
    final d = await _open(tester, fake: fake, open: 'Friday wrap-up');
    final toggle = tester.widget<Toggle>(_onceToggle);
    expect(toggle.onChanged, isNull);
    expect(
      find.ancestor(
        of: _onceToggle,
        matching: find.byWidgetPredicate(
          (w) => w is Tooltip && w.message == assistantBeta2Why,
        ),
      ),
      findsOne,
    );
    // Run late if missed still switches.
    expect(tester.widget<Toggle>(_lateToggle).onChanged, isNotNull);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('the dream’s sheet has no Once a day', (tester) async {
    final d = await _open(tester, open: 'Memory consolidation');
    expect(_inSheet(find.text('Once a day')), findsNothing);
    expect(_field('schedule-once'), findsNothing);
    await closeView(tester, d);
  }, variant: onMac);

  group('a file changed while its sheet is open', () {
    /// The agent rewrites friday-wrap-up.md's task, its header as it was.
    void agentEdits(FakeDaemon fake) => fake.writeSchedule(
      'friday-wrap-up.md',
      name: 'Friday wrap-up',
      when: 'fri 16:00',
      on: false,
      task: 'Sum up the week, and also check the forum.',
    );

    List<SaveScheduleRequest> written(FakeDaemon fake) =>
        fake.asked<SaveScheduleRequest>().where((r) => !r.checkOnly).toList();

    testWidgets('Save writes nothing over it: it says so and shows its '
        'new text; a Save after goes', (tester) async {
      final fake = _fake();
      final d = await _open(tester, fake: fake, open: 'Friday wrap-up');
      await tester.enterText(_field('schedule-name'), 'Week in review');
      await tester.pump();
      agentEdits(fake);
      await tester.tap(_save);
      await tester.pumpAndSettle();
      expect(written(fake), isEmpty);
      expect(_inSheet(find.text(changedSinceRead)), findsOne);
      expect(
        _text(tester, 'schedule-task'),
        'Sum up the week, and also check the forum.',
      );
      expect(_text(tester, 'schedule-name'), 'Friday wrap-up');
      await tester.enterText(_field('schedule-name'), 'Week in review');
      await tester.pump();
      expect(_inSheet(find.text(changedSinceRead)), findsNothing);
      await tester.tap(_save);
      await tester.pumpAndSettle();
      expect(
        (written(fake).single.name, written(fake).single.task),
        ('Week in review', 'Sum up the week, and also check the forum.'),
      );
      expect(_inSheet(find.text('Saved')), findsOne);
      await closeView(tester, d);
    }, variant: onMac);

    testWidgets('a file that can’t be read as Save, Run late if missed or '
        'Once a day is pressed: it says why and keeps what was typed', (
      tester,
    ) async {
      var away = false;
      final fake = _fake()
        ..on(
          (input) => away && input is GetFileRequest
              ? throw ConnectException(Code.unavailable, 'Nushi is restarting')
              : null,
        );
      final d = await _open(tester, fake: fake, open: 'Friday wrap-up');
      await tester.enterText(_field('schedule-name'), 'Week in review');
      await tester.enterText(_field('schedule-task'), 'Count the loaves.');
      await tester.pump();
      for (final press in [_save, _lateToggle, _onceToggle]) {
        away = true;
        await tester.tap(press);
        await tester.pumpAndSettle();
        expect(
          _inSheet(
            find.text(
              "Can't read schedules/friday-wrap-up.md: Nushi is restarting",
            ),
          ),
          findsOne,
        );
        expect(_text(tester, 'schedule-name'), 'Week in review');
        expect(_text(tester, 'schedule-task'), 'Count the loaves.');
        // Back, and listed again: still as typed.
        away = false;
        fake.sendSchedulesChanged();
        await tester.pumpAndSettle();
        expect(_text(tester, 'schedule-task'), 'Count the loaves.');
      }
      expect(written(fake), isEmpty);
      await tester.tap(_save);
      await tester.pumpAndSettle();
      expect(
        (written(fake).single.name, written(fake).single.task),
        ('Week in review', 'Count the loaves.'),
      );
      await closeView(tester, d);
    }, variant: onMac);

    testWidgets('only its task changed: shown as the schedules change, '
        'typed edits kept', (tester) async {
      final fake = _fake();
      final d = await _open(tester, fake: fake, open: 'Friday wrap-up');
      // The row stays as it was: no row holds a task.
      agentEdits(fake);
      fake.sendSchedulesChanged();
      await tester.pumpAndSettle();
      expect(
        _text(tester, 'schedule-task'),
        'Sum up the week, and also check the forum.',
      );
      expect(_saveOn(tester), isNull);
      await tester.enterText(_field('schedule-task'), 'Sum up the week.');
      await tester.pump();
      fake
        ..writeSchedule(
          'friday-wrap-up.md',
          name: 'Friday wrap-up',
          when: 'fri 16:00',
          on: false,
          task: 'Count the jars of jam.',
        )
        ..sendSchedulesChanged();
      await tester.pumpAndSettle();
      expect(_text(tester, 'schedule-task'), 'Sum up the week.');
      await closeView(tester, d);
    }, variant: onMac);

    testWidgets('Run late if missed writes nothing over it either', (
      tester,
    ) async {
      final fake = _fake();
      final d = await _open(tester, fake: fake, open: 'Friday wrap-up');
      agentEdits(fake);
      await tester.tap(_lateToggle);
      await tester.pumpAndSettle();
      expect(written(fake), isEmpty);
      expect(_inSheet(find.text(changedSinceRead)), findsOne);
      expect(
        _text(tester, 'schedule-task'),
        'Sum up the week, and also check the forum.',
      );
      await closeView(tester, d);
    }, variant: onMac);

    for (final b in renderThemes) {
      for (final width in [1700.0, 720.0]) {
        final w = width.toInt();
        renderTest('Save refused, $w wide, ${b.name}', (tester) async {
          final fake = _fake();
          final d = await _open(
            tester,
            fake: fake,
            size: Size(width, 900),
            brightness: b,
            open: 'Friday wrap-up',
          );
          await tester.enterText(_field('schedule-name'), 'Week in review');
          await tester.pump();
          agentEdits(fake);
          await tester.tap(_save);
          await tester.pumpAndSettle();
          expectTextInside(tester, width);
          await render(
            tester,
            find.byType(NushiApp),
            'schedule_sheet_changed_${w}_${b.name}',
          );
          await closeView(tester, d);
        }, variant: onMac);
      }
    }

    testWidgets("the sheet's own saves, and On, are no change to it", (
      tester,
    ) async {
      final fake = _fake();
      final d = await _open(tester, fake: fake, open: 'Friday wrap-up');
      for (final t in ['Sum up the week.', 'Sum up the week in a line.']) {
        await tester.enterText(_field('schedule-task'), t);
        await tester.pump();
        await tester.tap(_save);
        await tester.pumpAndSettle();
        expect(written(fake).last.task, t);
      }
      await tester.tap(_lateToggle);
      await tester.pumpAndSettle();
      expect(written(fake).last.late, isTrue);
      // On writes its line of the file, as the daemon's switch does.
      await tester.enterText(_field('schedule-name'), 'Week in review');
      await tester.pump();
      fake.writeSchedule(
        'friday-wrap-up.md',
        name: 'Friday wrap-up',
        when: 'fri 16:00',
        on: true,
        late: true,
        task: 'Sum up the week in a line.',
      );
      await tester.tap(_save);
      await tester.pumpAndSettle();
      expect(written(fake).last.name, 'Week in review');
      expect(_inSheet(find.text(changedSinceRead)), findsNothing);
      await closeView(tester, d);
    }, variant: onMac);
  });

  testWidgets('a refused save shows the daemon’s words under Save', (
    tester,
  ) async {
    final fake = _fake()..readsWhens(refuse: 'The assistant is off.');
    final d = await _open(tester, fake: fake, open: 'Friday wrap-up');
    await tester.enterText(_field('schedule-task'), 'Sum up the week.');
    await tester.pump();
    await tester.tap(_save);
    await tester.pumpAndSettle();
    expect(_inSheet(find.text('The assistant is off.')), findsOne);
    expect(find.text('Saved'), findsNothing);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('Delete… asks, then the file goes and the sheet with it', (
    tester,
  ) async {
    final fake = _fake();
    final d = await _open(tester, fake: fake, open: 'Friday wrap-up');
    await tester.tap(_inSheet(buttonLabeled('Delete…')));
    await tester.pumpAndSettle();
    expect(find.text(deleteQuestion('Friday wrap-up')), findsOne);
    expect(find.text(deleteNote), findsOne);
    await tester.tap(buttonLabeled('Cancel'));
    await tester.pumpAndSettle();
    expect(fake.asked<DeleteScheduleRequest>(), isEmpty);
    final gate = _hold<DeleteScheduleRequest>(fake);
    final delete = _inSheet(buttonLabeled('Delete…'));
    final at = tester.getRect(delete);
    await tester.tap(delete);
    await tester.pumpAndSettle();
    await tester.tap(buttonLabeled('Delete'));
    await tester.pump(Waits.loading * 2);
    await tester.pumpAndSettle();
    _expectRunning(tester, delete, 'Delete…', at);
    gate.complete();
    await tester.pumpAndSettle();
    expect(
      fake.asked<DeleteScheduleRequest>().single.file,
      'friday-wrap-up.md',
    );
    expect(find.byType(ScheduleSheet), findsNothing);
    expect(find.text('Friday wrap-up'), findsNothing);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a file that doesn’t read: why over its fields, filled from '
      'what it holds, saved to mend it', (tester) async {
    final fake = _fake();
    final d = await _open(tester, fake: fake, open: 'Garden log');
    expect(
      _inSheet(find.textContaining("Can't read schedules/garden-log.md")),
      findsOne,
    );
    expect(_text(tester, 'schedule-when'), 'daily 5am');
    expect(_text(tester, 'schedule-task'), 'Add one line on what grew today.');
    expect(_inSheet(find.text("'5am' is not a time like 05:00.")), findsOne);
    // Its On is fixed until the file reads, saying why.
    final on = _inSheet(find.byType(Toggle)).first;
    expect(tester.widget<Toggle>(on).onChanged, isNull);
    expect(_saveOn(tester), isNull);
    await tester.enterText(_field('schedule-when'), 'daily 05:00');
    await tester.pumpAndSettle();
    expect(_saveOn(tester), isNotNull);
    await tester.tap(_save);
    await tester.pumpAndSettle();
    final saved = fake
        .asked<SaveScheduleRequest>()
        .where((r) => !r.checkOnly)
        .single;
    expect(
      (saved.when, saved.task),
      ('daily 05:00', 'Add one line on what grew today.'),
    );
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('the dream’s sheet: its rules, built-in steps folded, Dream '
      'now, Restore off saying why, its runs in Memory', (tester) async {
    final fake = _fake();
    final d = await _open(tester, fake: fake, open: 'Memory consolidation');
    expect(_field('schedule-name'), findsNothing);
    expect(_inSheet(find.text('Run late if missed')), findsNothing);
    expect(_inSheet(buttonLabeled('Delete…')), findsNothing);
    expect(_inSheet(find.text(dreamOnNote)), findsOne);
    expect(_inSheet(find.text('Your consolidation rules')), findsOne);
    expect(_inSheet(find.text(dreamRulesNote)), findsOne);
    expect(
      _text(tester, 'schedule-task'),
      'Never merge or drop lines about the greenhouse plan.',
    );
    // The built-in steps, folded, then shown to read; the label stays.
    expect(find.byKey(const ValueKey('dream-steps')), findsNothing);
    final show = _inSheet(find.text('Show built-in steps'));
    final at = tester.getRect(show);
    await tester.tap(show);
    await tester.pumpAndSettle();
    expect(
      tester
          .widget<SelectableText>(find.byKey(const ValueKey('dream-steps')))
          .data,
      fake.dreamSteps.trim(),
    );
    expect(tester.getRect(show), at);
    // Restore: off while the file reads, saying why.
    final restore = _inSheet(buttonLabeled('Restore'));
    expect(tester.widget<Button>(restore).onPressed, isNull);
    expect(tester.widget<Button>(restore).tooltip, restoreWhy);
    expect(_inSheet(find.text(restoreWhy)), findsOne);
    // Dream now: its spinner on itself, held where it is.
    final now = _inSheet(buttonLabeled('Consolidate now'));
    final nowAt = tester.getRect(now);
    await tester.tap(now);
    await tester.pumpAndSettle();
    expect(fake.runsNow.single.file, 'dream.md');
    // It says what it does while the run goes on, at its size.
    expect(now, findsNothing);
    final running = _inSheet(buttonLabeled('Consolidating…'));
    expect(tester.widget<Button>(running).onPressed, isNull);
    expect(tester.widget<Button>(running).running, isTrue);
    expect(tester.getRect(running), nowAt);
    expect(_inSheet(find.text('Consolidating')), findsOne);
    await tester.tap(_inSheet(find.text('See or undo in Memory')));
    await tester.pumpAndSettle();
    expect(d.place, const AssistantPlace(AssistantPage.memory));
    // It asked for the dream: Memory opens on its Last dream.
    expect(find.byType(DreamCard), findsOne);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('the dream’s rules saved, with no late line', (tester) async {
    final fake = _fake();
    final d = await _open(tester, fake: fake, open: 'Memory consolidation');
    await tester.enterText(_field('schedule-when'), 'daily 05:00');
    await tester.enterText(
      _field('schedule-task'),
      'Never merge lines about the greenhouse plan.',
    );
    await tester.pumpAndSettle();
    expect(_inSheet(find.text('Daily at 05:00')), findsOne);
    await tester.tap(_save);
    await tester.pumpAndSettle();
    final saved = fake
        .asked<SaveScheduleRequest>()
        .where((r) => !r.checkOnly)
        .single;
    expect(
      (saved.file, saved.name, saved.when, saved.task, saved.late),
      (
        'dream.md',
        'Memory consolidation',
        'daily 05:00',
        'Never merge lines about the greenhouse plan.',
        false,
      ),
    );
    expect(_inSheet(find.text('Saved')), findsOne);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a dream file that doesn’t read: why over it, Restore writes '
      'it back', (tester) async {
    final fake = _fake();
    fake.schedules.first
      ..problem =
          "Can't read schedules/dream.md: '5am' is not a time like 05:00."
      ..on = false
      ..clearNext();
    fake.scheduleFiles();
    final d = await _open(tester, fake: fake, open: 'Memory consolidation');
    expect(
      _inSheet(find.textContaining("Can't read schedules/dream.md")),
      findsOne,
    );
    expect(_inSheet(find.text(restoreWhy)), findsNothing);
    expect(
      tester
          .widget<Button>(_inSheet(buttonLabeled('Consolidate now')))
          .onPressed,
      isNull,
    );
    final gate = _hold<RestoreAssistantFileRequest>(fake);
    final restore = _inSheet(buttonLabeled('Restore'));
    final at = tester.getRect(restore);
    await tester.tap(restore);
    await tester.pump(Waits.loading * 2);
    _expectRunning(tester, restore, 'Restore', at);
    gate.complete();
    await tester.pumpAndSettle();
    expect(fake.asked<RestoreAssistantFileRequest>().single.what, 'dream');
    await closeView(tester, d);
  }, variant: onMac);

  /// The sheet's Stop.
  Finder stop() => _inSheet(buttonLabeled('Stop'));

  testWidgets('Stop a started run: its spinner on itself, then how it '
      'ended', (tester) async {
    final fake = _fake();
    final d = await _open(tester, fake: fake, open: 'Morning prep');
    expect(_inSheet(find.text('Running 4 min')), findsOne);
    final at = tester.getRect(stop());
    await tester.tap(stop());
    await tester.pumpAndSettle();
    expect(fake.asked<StopScheduleRunRequest>().single.file, 'morning-prep.md');
    expect(_inSheet(find.textContaining('interrupted')), findsOne);
    // Stop stays where it was, its label kept, off now nothing runs.
    expect(tester.getRect(stop()), at);
    expect(shownLabel(tester, stop()), 'Stop');
    expect(tester.widget<Button>(stop()).onPressed, isNull);
    expect(tester.widget<Button>(stop()).tooltip, idleWhy);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('Stop the dream', (tester) async {
    final fake = _fake();
    fake.schedules.first.running = ScheduleRun(
      id: 'dream-now',
      file: 'dream.md',
      name: 'Memory consolidation',
      started: msAgo(const Duration(minutes: 2)),
    );
    final d = await _open(tester, fake: fake, open: 'Memory consolidation');
    expect(_inSheet(find.text('Consolidating 2 min')), findsOne);
    await tester.tap(stop());
    await tester.pumpAndSettle();
    expect(fake.asked<StopScheduleRunRequest>().single.file, 'dream.md');
    expect(_inSheet(find.textContaining('interrupted')), findsOne);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a run waiting behind another turn: Stop off, saying why', (
    tester,
  ) async {
    final fake = _fake();
    fake.schedules
        .firstWhere((s) => s.file == 'rain-check.md')
        .running = ScheduleRun(
      id: 'rain-now',
      file: 'rain-check.md',
      name: 'Rain check',
      due: Int64(fixtureNow.millisecondsSinceEpoch),
    );
    final d = await _open(tester, fake: fake, open: 'Rain check');
    expect(_inSheet(find.text('Queued')), findsOne);
    expect(_inSheet(find.text(queuedWhy)), findsOne);
    expect(tester.widget<Button>(stop()).onPressed, isNull);
    expect(tester.widget<Button>(stop()).tooltip, queuedWhy);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a run that ended as Stop was pressed: the daemon’s words', (
    tester,
  ) async {
    final fake = _fake()
      ..on(
        (i) => i is StopScheduleRunRequest
            ? throw ConnectException(
                Code.failedPrecondition,
                'That run has ended. Nothing was stopped.',
              )
            : null,
      );
    final d = await _open(tester, fake: fake, open: 'Morning prep');
    await tester.tap(stop());
    await tester.pumpAndSettle();
    final words = _inSheet(
      find.text('That run has ended. Nothing was stopped.'),
    );
    expect(words, findsOne);
    // The run ends: the words stay; nothing else was asked.
    final row = fake.schedules.firstWhere((s) => s.file == 'morning-prep.md');
    final ran = row.running.deepCopy();
    row.clearRunning();
    fake.sendSchedulesChanged();
    await tester.pumpAndSettle();
    expect(words, findsOne);
    // A later run starts and ends: the old refusal is not its.
    row.running = ran.deepCopy()..id = 'morning-prep-later';
    fake.sendSchedulesChanged();
    await tester.pumpAndSettle();
    expect(words, findsNothing);
    row.clearRunning();
    fake.sendSchedulesChanged();
    await tester.pumpAndSettle();
    expect(words, findsNothing);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('nothing runs: Stop off, saying why', (tester) async {
    final d = await _open(tester, open: 'Friday wrap-up');
    expect(tester.widget<Button>(stop()).onPressed, isNull);
    expect(tester.widget<Button>(stop()).tooltip, idleWhy);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('Open in Files opens its file beside the page', (tester) async {
    final d = await _open(tester, open: 'Rain check');
    await tester.tap(_inSheet(find.text('Open in Files')));
    await tester.pumpAndSettle();
    expect(find.byType(FilesPane), findsOne);
    expect(d.assistantChat!.files.shown.value?.path, 'schedules/rain-check.md');
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a daemon without the sheet: a row opens its file', (
    tester,
  ) async {
    final fake = _fake()..beforeBeta2();
    final d = await _open(tester, fake: fake);
    await tester.tap(_rowNamed('Rain check'));
    await tester.pumpAndSettle();
    expect(find.byType(ScheduleSheet), findsNothing);
    expect(d.assistantChat!.files.shown.value?.path, 'schedules/rain-check.md');
    await closeView(tester, d);
  }, variant: onMac);

  test('a file’s text read as the daemon reads it', () {
    final cases = {
      'name: A\nwhen: daily 07:30\non: true\n---\nWater the ferns.\n':
          const ScheduleText(
            name: 'A',
            when: 'daily 07:30',
            on: true,
            task: 'Water the ferns.',
          ),
      // A front matter's dashes, a late line, a once a day line, the
      // task's indent and a second dash line kept.
      '\u{feff}---\nName: B\nwhen: fri 16:00\non: false\nlate: run\n'
          'Once a day: true\n---\n\n'
          '  - first\n---\nmore\n\n': const ScheduleText(
        name: 'B',
        when: 'fri 16:00',
        late: true,
        onceADay: true,
        task: '  - first\n---\nmore',
      ),
      // once a day: false is the default.
      'name: E\nwhen: daily 07:30\non: true\nonce a day: false\n---\nX':
          const ScheduleText(
            name: 'E',
            when: 'daily 07:30',
            on: true,
            task: 'X',
          ),
      // A line that isn't a header line is passed over; the first of a
      // key twice kept.
      'name: C\nevery morning\nwhen: daily 5am\nwhen: daily 06:00\n---\nX':
          const ScheduleText(name: 'C', when: 'daily 5am', task: 'X'),
      // No dash line: no task.
      'name: D\nwhen: daily 07:30\n': const ScheduleText(
        name: 'D',
        when: 'daily 07:30',
      ),
      '': const ScheduleText(),
    };
    for (final MapEntry(key: text, value: want) in cases.entries) {
      final got = ScheduleText.of(text);
      expect(
        (got.name, got.when, got.on, got.late, got.onceADay, got.task),
        (want.name, want.when, want.on, want.late, want.onceADay, want.task),
        reason: text,
      );
    }
  });

  for (final b in Brightness.values) {
    testWidgets('the dream’s sheet, ${b.name}', (tester) async {
      sidebarHidden.value = true;
      final d = await _open(
        tester,
        size: const Size(1500, 900),
        brightness: b,
        open: 'Memory consolidation',
      );
      await tester.tap(_inSheet(find.text('Show built-in steps')));
      await tester.pumpAndSettle();
      await expectLater(
        find.byType(ScheduleSheet),
        matchesGoldenFile('goldens/schedule_sheet_dream_${b.name}.png'),
      );
      await closeView(tester, d);
    }, variant: onMac);

    testWidgets('the sheet, ${b.name}', (tester) async {
      sidebarHidden.value = true;
      final d = await _open(
        tester,
        size: const Size(1500, 900),
        brightness: b,
        open: 'Rain check',
      );
      await expectLater(
        find.byType(ScheduleSheet),
        matchesGoldenFile('goldens/schedule_sheet_${b.name}.png'),
      );
      await closeView(tester, d);
    }, variant: onMac);
  }

  group('renders', () {
    for (final b in renderThemes) {
      for (final width in [1700.0, 720.0]) {
        for (final name in [
          'Morning prep',
          'Garden log',
          'Memory consolidation',
        ]) {
          final w = width.toInt();
          final slug = name.toLowerCase().replaceAll(' ', '_');
          renderTest('the sheet of $name, $w wide, ${b.name}', (tester) async {
            final d = await _open(
              tester,
              size: Size(width, 900),
              brightness: b,
              open: name,
            );
            expectTextInside(tester, width);
            await render(
              tester,
              find.byType(NushiApp),
              'schedule_sheet_${slug}_${w}_${b.name}',
            );
            await closeView(tester, d);
          }, variant: onMac);
        }
        renderTest('the sheet of a once a day schedule skipped today, '
            '${width.toInt()} wide, ${b.name}', (tester) async {
          final d = await _open(
            tester,
            fake: shedKeySkippedToday(_fake())..scheduleFiles(),
            size: Size(width, 900),
            brightness: b,
          );
          // Narrow, its row is below the fold.
          await tester.ensureVisible(_rowNamed('Shed key'));
          await tester.pumpAndSettle();
          await tester.tap(_rowNamed('Shed key'));
          await tester.pumpAndSettle();
          expect(tester.widget<Toggle>(_onceToggle).value, isTrue);
          expectTextInside(tester, width);
          await render(
            tester,
            find.byType(NushiApp),
            'schedule_sheet_once_${width.toInt()}_${b.name}',
          );
          await closeView(tester, d);
        }, variant: onMac);
        final w = width.toInt();
        renderTest('typed edits asked about, $w wide, ${b.name}', (
          tester,
        ) async {
          final d = await _open(
            tester,
            size: Size(width, 900),
            brightness: b,
            open: 'Morning prep',
          );
          await tester.enterText(
            _field('schedule-task'),
            'Also check the forum.',
          );
          await tester.pump();
          await tester.tap(
            find.byTooltip(width < 1000 ? 'Back to Schedules' : 'Close'),
          );
          await tester.pumpAndSettle();
          expectTextInside(tester, width);
          await render(
            tester,
            find.byType(NushiApp),
            'schedule_sheet_discard_${w}_${b.name}',
          );
          await tester.tap(buttonLabeled('Cancel'));
          await tester.pumpAndSettle();
          await closeView(tester, d);
        }, variant: onMac);
      }
    }
  });
}

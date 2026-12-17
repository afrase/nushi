import 'dart:async';
import 'dart:io';

import 'package:fixnum/fixnum.dart';
import 'package:flutter/rendering.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/controls/controls.dart';
import 'package:nushi/controls/toast.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/main.dart';
import 'package:nushi/motion/motion.dart';
import 'package:nushi/motion/spinner.dart';
import 'package:nushi/native/native.dart';
import 'package:nushi/settings/settings.dart';
import 'package:nushi/settings/settings_rows.dart';
import 'package:nushi/text/clock.dart';
import 'package:nushi/transcript/copy_selection.dart';

import 'fake_app_install.dart';
import 'fake_daemon.dart';
import 'harness.dart';
import 'settings_harness.dart';
import 'spell_harness.dart' show FakeSpeller;

/// Settings at [section] on a fake daemon: sleep after 30 minutes.
Future<(FakeDaemon, Daemon)> _open(
  WidgetTester tester,
  SettingsSection section,
) async {
  final fake = FakeDaemon([])
    ..settings = Settings(
      sleepAfterMinutes: 30,
      debugLog: false,
      keepTranscripts: true,
      transcriptDays: 90,
    );
  final d = await fake.connect(tester);
  await pumpSettings(tester, d, section);
  return (fake, d);
}

void main() {
  setUpAll(loadFonts);

  testWidgets('the font, its size and the sleep time are menus that look '
      'it; Show logs is a button', (tester) async {
    final mouse = await addMouse(tester);
    Future<MouseCursor> over(String text) async {
      await mouse.moveTo(tester.getCenter(find.text(text)));
      await tester.pump();
      return RendererBinding.instance.mouseTracker.debugDeviceActiveCursor(1)!;
    }

    for (final (section, control, label) in [
      (SettingsSection.terminal, 'JetBrains Mono', 'Font'),
      (SettingsSection.terminal, '12.5', 'Size'),
      (SettingsSection.general, 'After 30 minutes', 'Sleep idle chats'),
      (SettingsSection.logs, 'Show logs', 'Debug lines'),
    ]) {
      final (_, d) = await _open(tester, section);
      expect(await over(control), SystemMouseCursors.click, reason: control);
      expect(await over(label), SystemMouseCursors.basic, reason: label);
      d.dispose();
    }
  });

  testWidgets('a sleep time picked is set', (tester) async {
    final (fake, d) = await _open(tester, SettingsSection.general);
    await tester.tap(find.text('After 30 minutes'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('1 hour'));
    await tester.pumpAndSettle();
    expect(fake.setSettings.last.sleepAfterMinutes, 60);
    d.dispose();
  });

  // UX review, finding 15: remembered, not the View menu's state alone.
  testWidgets('the appearance is a setting, kept in app.json', (tester) async {
    final (_, d) = await _open(tester, SettingsSection.appearance);
    final mode = find.byKey(const ValueKey('appearance-mode'));
    expect(find.descendant(of: mode, matching: find.text('System')), findsOne);
    await tester.tap(find.descendant(of: mode, matching: find.text('Dark')));
    await tester.pumpAndSettle();
    expect(appearance.value, ThemeMode.dark);
    expect(readSaved()['appearance'], 'dark');
    // The segments say it.
    expect(tester.widget<Segmented<ThemeMode>>(mode).value, ThemeMode.dark);
    d.dispose();
  });

  testWidgets('General: "Enter starts a new line" is a switch, off at '
      'first, that sets the pref and keeps it in app.json', (tester) async {
    final d = await pumpSettingsApp(
      tester,
      settingsFake(),
      SettingsSection.general,
    );
    final row = find.widgetWithText(SettingsRow, 'Enter starts a new line');
    expect(
      find.descendant(
        of: row,
        matching: find.text('Send with ⌘⏎ or the Send button.'),
      ),
      findsOne,
    );
    final toggle = find.descendant(
      of: row,
      matching: find.byType(SettingsSwitch),
    );
    expect(tester.widget<SettingsSwitch>(toggle).value, isFalse);
    await tester.tap(toggle);
    await tester.pumpAndSettle();
    expect(enterStartsLine.value, isTrue);
    expect(tester.widget<SettingsSwitch>(toggle).value, isTrue);
    expect(readSaved()['enterStartsLine'], isTrue);
    d.dispose();
  }, variant: onMac);

  testWidgets('General: "Copy selected text as" is Markdown at first, after '
      '"Enter starts a new line" and before "Vim mode"; As shown sets the '
      'pref and keeps it in app.json', (tester) async {
    final d = await pumpSettingsApp(
      tester,
      settingsFake(),
      SettingsSection.general,
    );
    final form = find.byKey(const ValueKey('copy-selection-as'));
    expect(tester.widget<Segmented<CopyForm>>(form).value, CopyForm.markdown);
    final row = find.widgetWithText(SettingsRow, 'Copy selected text as');
    expect(
      find.descendant(
        of: row,
        matching: find.text("For ⌘C, Vim's y and Copy. ⇧⌘C copies the other."),
      ),
      findsOne,
    );
    double top(String label) => tester.getTopLeft(find.text(label)).dy;
    expect(
      top('Enter starts a new line'),
      lessThan(top('Copy selected text as')),
    );
    expect(top('Copy selected text as'), lessThan(top('Vim mode')));
    await tester.tap(
      find.descendant(of: form, matching: find.text('As shown')),
    );
    await tester.pumpAndSettle();
    expect(copySelectionAs.value, CopyForm.shown);
    expect(tester.widget<Segmented<CopyForm>>(form).value, CopyForm.shown);
    expect(readSaved()['copySelectionAs'], 'shown');
    d.dispose();
  }, variant: onMac);

  testWidgets('General: "Agents can message chats" shows once the daemon '
      'says it, and its switch sets it there', (tester) async {
    final fake = settingsFake();
    final d = await pumpSettingsApp(tester, fake, SettingsSection.general);
    expect(find.text('Agents can message chats'), findsNothing);
    d.dispose();
    fake.settings.agentsMessageChats = true;
    final again = await pumpSettingsApp(tester, fake, SettingsSection.general);
    final row = find.widgetWithText(SettingsRow, 'Agents can message chats');
    expect(
      find.descendant(
        of: row,
        matching: find.text(
          'Off drops the messages from chats still waiting in a queue.',
        ),
      ),
      findsOne,
    );
    final toggle = find.descendant(
      of: row,
      matching: find.byType(SettingsSwitch),
    );
    expect(tester.widget<SettingsSwitch>(toggle).value, isTrue);
    await tester.tap(toggle);
    await tester.pumpAndSettle();
    expect(fake.setSettings.last.agentsMessageChats, isFalse);
    again.dispose();
  }, variant: onMac);

  for (final size in const [Size(1700, 1000), Size(720, 900)]) {
    renderTest('"Agents can message chats", at ${size.width.round()} wide', (
      tester,
    ) async {
      for (final b in Brightness.values) {
        final fake = settingsFake();
        fake.settings.agentsMessageChats = true;
        final d = await pumpSettingsApp(
          tester,
          fake,
          SettingsSection.general,
          size: size,
          brightness: b,
        );
        expect(expectControlsAtEdge(tester), greaterThan(0));
        expectTextInside(tester, size.width);
        await render(
          tester,
          find.byType(MaterialApp),
          'agents-message-chats-${size.width.round()}-${b.name}',
        );
        await closeView(tester, d);
      }
    }, variant: onMac);
  }

  for (final size in const [Size(1700, 1000), Size(720, 900)]) {
    renderTest('"Copy selected text as", at ${size.width.round()} wide', (
      tester,
    ) async {
      for (final b in Brightness.values) {
        final d = await pumpSettingsApp(
          tester,
          settingsFake(),
          SettingsSection.general,
          size: size,
          brightness: b,
        );
        expect(expectControlsAtEdge(tester), greaterThan(0));
        expectTextInside(tester, size.width);
        await render(
          tester,
          find.byType(MaterialApp),
          'copy-md-settings-${size.width.round()}-${b.name}',
        );
        await closeView(tester, d);
      }
    }, variant: onMac);
  }

  testWidgets('General: the chat rows are one group, not a group of one row '
      'each; Check now is a button that asks, and says the version', (
    tester,
  ) async {
    native.speller = FakeSpeller({});
    final fake = settingsFake();
    var asked = 0;
    fake.on((input) {
      if (input is! CheckForUpdatesRequest) return null;
      asked++;
      return CheckForUpdatesResponse(
        update: UpdateCheck(latest: '1.2.0', checkedMs: Int64(1)),
      );
    });
    final d = await pumpSettingsApp(tester, fake, SettingsSection.general);
    final chats = find.ancestor(
      of: find.text('Sleep idle chats'),
      matching: find.byType(SettingsGroup),
    );
    for (final row in [
      'Check spelling while typing',
      'Enter starts a new line',
      'Copy selected text as',
      'Open local links in built-in browser',
    ]) {
      expect(find.descendant(of: chats, matching: find.text(row)), findsOne);
    }
    expect(find.text('Composer'), findsNothing);
    expect(find.text('Browser'), findsNothing);
    // Each description is one line.
    for (final e in find.byType(SettingsRow).evaluate()) {
      final row = e.widget as SettingsRow;
      if (row.description == null) continue;
      final text = find.descendant(
        of: find.byWidget(row),
        matching: find.text(row.description!),
      );
      expect(tester.getSize(text).height, lessThan(20), reason: row.label);
    }
    // Check now: a button on the version's row, not a link.
    final version = find.widgetWithText(SettingsRow, 'Nushi 1.2.0');
    await tester.scrollUntilVisible(
      version,
      100,
      scrollable: find
          .descendant(
            of: find.byType(SettingsPage),
            matching: find.byType(Scrollable),
          )
          .first,
    );
    expect(
      find.descendant(of: version, matching: find.textContaining('up to date')),
      findsOne,
    );
    final check = find.descendant(
      of: version,
      matching: find.widgetWithText(Button, 'Check now'),
    );
    expect(check, findsOne);
    expect(find.widgetWithText(LinkText, 'Check now'), findsNothing);
    await tester.tap(check);
    await tester.pumpAndSettle();
    expect(asked, 1);
    await closeView(tester, d);
  }, variant: onMac);

  /// Settings › General scrolled to the updates' row, its check held
  /// until [answer] completes.
  Future<Daemon> checkNow(
    WidgetTester tester,
    Completer<CheckForUpdatesResponse> answer, {
    Size size = const Size(1700, 1000),
    Brightness brightness = Brightness.dark,
  }) async {
    native.speller = FakeSpeller({});
    final fake = settingsFake()
      ..on((input) => input is CheckForUpdatesRequest ? answer.future : null);
    final d = await pumpSettingsApp(
      tester,
      fake,
      SettingsSection.general,
      size: size,
      brightness: brightness,
    );
    await tester.scrollUntilVisible(
      find.byKey(const ValueKey('check-now')),
      100,
      scrollable: find
          .descendant(
            of: find.byType(SettingsPage),
            matching: find.byType(Scrollable),
          )
          .first,
    );
    await tester.pumpAndSettle();
    return d;
  }

  testWidgets('Check now is busy while it checks, a spinner in its '
      "label's place, keeping its place and width", (tester) async {
    final answer = Completer<CheckForUpdatesResponse>();
    final d = await checkNow(tester, answer);
    final button = find.byKey(const ValueKey('check-now'));
    final spinner = find.descendant(of: button, matching: find.byType(Spinner));
    final rest = tester.getRect(button);
    await tester.tap(button);
    await tester.pump(Waits.loading);
    expect(spinner, findsOneWidget);
    expect(tester.getRect(button), rest);
    answer.complete(
      CheckForUpdatesResponse(
        update: UpdateCheck(latest: '1.2.0', checkedMs: Int64(1)),
      ),
    );
    await tester.pumpAndSettle();
    expect(spinner, findsNothing);
    expect(tester.getRect(button), rest);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets("the version's row says each answer a check can give", (
    tester,
  ) async {
    final checked = Int64(clock().millisecondsSinceEpoch);
    for (final (latest, says) in [
      ('', 'Last checked just now, no release yet'),
      ('1.2.0', 'Last checked just now, up to date'),
      ('1.1.0', 'Last checked just now, the latest release is 1.1.0'),
    ]) {
      final fake = settingsFake()
        ..on(
          (input) => input is PingRequest
              ? PingResponse(
                  apiVersion: apiVersion,
                  version: '1.2.0',
                  update: UpdateCheck(latest: latest, checkedMs: checked),
                )
              : null,
        );
      final d = await pumpSettingsApp(tester, fake, SettingsSection.general);
      expect(find.text(says), findsOneWidget, reason: latest);
      await closeView(tester, d);
    }
  }, variant: onMac);

  // An update installed, its daemon not restarted yet (it waits for the
  // chats to be idle): the version's row names both, says so in the
  // update bar's words, and has its Restart now; with one version, the
  // app's, and Check now.
  for (final size in const [Size(1700, 1000), Size(720, 900)]) {
    testWidgets("the version's row names the app's and the daemon's "
        'versions while they differ (${size.width.round()} wide)', (
      tester,
    ) async {
      native.speller = FakeSpeller({});
      final checked = Int64(clock().millisecondsSinceEpoch);
      fakeInstall
        ..version = '0.69.0-beta.2+412'
        ..daemon = '/Applications/Nushi.app/nushid'
        ..daemonBuild = '100-2000';
      Future<Daemon> open(String daemonVersion, int api) {
        final fake = settingsFake()
          ..chats.add(
            chat(
              'z',
              'claude',
              'Add the sign-up page',
              status: ChatStatus(busy: true),
            ),
          )
          ..on(
            (input) => input is PingRequest
                ? PingResponse(
                    apiVersion: api,
                    version: daemonVersion,
                    build: '100-1000',
                    update: UpdateCheck(
                      version: '0.69.0-beta.2',
                      latest: '0.69.0-beta.2',
                      checkedMs: checked,
                    ),
                  )
                : null,
          );
        return pumpSettingsApp(
          tester,
          fake,
          SettingsSection.general,
          size: size,
        );
      }

      Future<void> toRow(String label) async {
        await tester.scrollUntilVisible(
          find.text(label),
          100,
          scrollable: find
              .descendant(
                of: find.byType(SettingsPage),
                matching: find.byType(Scrollable),
              )
              .first,
        );
        await tester.pumpAndSettle();
      }

      var d = await open('0.68.0-beta.14', apiVersion - 2);
      const both = 'App 0.69.0-beta.2, daemon 0.68.0-beta.14';
      await toRow(both);
      expect(
        find.text('Last checked just now, up to date'),
        findsOne,
        reason: 'the app has the release the daemon says is out',
      );
      final note = find.text(
        'Nushi will update its daemon when the chats are idle.',
      );
      expect(
        find.descendant(of: find.byType(SettingsPage), matching: note),
        findsOne,
      );
      expect(find.byKey(const ValueKey('check-now')), findsNothing);
      final restart = find.descendant(
        of: find.byType(SettingsPage),
        matching: find.text('Restart now'),
      );
      expect(restart, findsOne);
      expectTextInside(tester, size.width);
      await render(
        tester,
        find.byType(NushiApp),
        'settings_updates_behind_${size.width.round()}',
      );
      // The update bar's restart: it asks before it stops a turn.
      await tester.tap(restart);
      await tester.pumpAndSettle();
      expect(find.text('Restart the daemon?'), findsOne);
      await tester.tap(find.text('Cancel'));
      await tester.pumpAndSettle();
      expect(fakeInstall.stopped, isEmpty);
      await closeView(tester, d);

      // The same release: the app's version, and Check now.
      fakeInstall.daemonBuild = '100-1000';
      d = await open('0.69.0-beta.2', apiVersion);
      await toRow('Nushi 0.69.0-beta.2');
      expect(find.textContaining('daemon 0.'), findsNothing);
      expect(find.byKey(const ValueKey('check-now')), findsOne);
      await closeView(tester, d);
    }, variant: onMac);
  }

  // Check now in Settings: its button shows the wait, its row the answer
  // ("Last checked just now, up to date"), where the press was (ADR
  // 0153); no toast says either over Settings.
  for (final size in const [Size(1700, 1000), Size(720, 900)]) {
    testWidgets('Check now: the button shows the wait and the row the '
        'answer, no toast (${size.width.round()} wide)', (tester) async {
      final answer = Completer<CheckForUpdatesResponse>();
      final d = await checkNow(tester, answer, size: size);
      final name = 'settings_check_now_${size.width.round()}';
      await tester.tap(find.byKey(const ValueKey('check-now')));
      await tester.pump(Waits.slow + Motion.enter + Waits.loading);
      await render(tester, find.byType(MaterialApp), '${name}_waiting');
      final waiting = find.text('Checking for updates…');
      final spinners = find.byType(Spinner).evaluate().length;
      answer.complete(
        CheckForUpdatesResponse(
          update: UpdateCheck(
            latest: '1.2.0',
            checkedMs: Int64(clock().millisecondsSinceEpoch),
          ),
        ),
      );
      await tester.pump();
      await tester.pump(Motion.enter + Motion.exit);
      await render(tester, find.byType(MaterialApp), '${name}_answered');
      expect(waiting, findsNothing);
      expect(spinners, 1, reason: "the button's alone while it checks");
      expect(find.text('Nushi is up to date (1.2.0).'), findsNothing);
      expect(find.byType(ToastLine), findsNothing);
      // The row says it (the fake's pings may date the check again).
      expect(find.textContaining(', up to date'), findsOneWidget);
      await closeView(tester, d);
    }, variant: onMac);
  }

  for (final size in const [Size(1700, 1000), Size(720, 900)]) {
    renderTest('Check now at rest and busy, at ${size.width.round()} wide', (
      tester,
    ) async {
      for (final b in Brightness.values) {
        final answer = Completer<CheckForUpdatesResponse>();
        final d = await checkNow(tester, answer, size: size, brightness: b);
        final name = 'settings_check_now_${size.width.round()}_${b.name}';
        await render(tester, find.byType(MaterialApp), name);
        await tester.tap(find.byKey(const ValueKey('check-now')));
        await tester.pump(Waits.loading);
        await render(tester, find.byType(MaterialApp), '${name}_checking');
        answer.complete(CheckForUpdatesResponse(update: UpdateCheck()));
        await tester.pumpAndSettle();
        await closeView(tester, d);
      }
    }, variant: onMac);
  }

  testWidgets(
    'Start at login heads Startup and updates, not the chats’ group',
    (tester) async {
      (native.install as FakeAppInstall).daemon = '/Applications/nushid';
      const channel = MethodChannel('nushi/login');
      final messenger =
          TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger
            ..setMockMethodCallHandler(channel, (_) async => 'enabled');
      addTearDown(() => messenger.setMockMethodCallHandler(channel, null));
      final fake = FakeDaemon([])
        ..settings = Settings(sleepAfterMinutes: 30, checkUpdates: true);
      final d = await fake.connect(tester);
      await pumpSettings(tester, d, SettingsSection.general);
      Finder inGroup(String title) => find.ancestor(
        of: find.text(title),
        matching: find.byType(SettingsGroup),
      );
      final login = find.ancestor(
        of: find.text('Start at login'),
        matching: find.byType(SettingsGroup),
      );
      expect(login, findsOne);
      expect(tester.widget<SettingsGroup>(login).title, 'Startup and updates');
      expect(inGroup('Sleep idle chats'), isNot(login.evaluate().single));
      // First in it, over Check for updates.
      expect(
        tester.getRect(find.text('Start at login')).top,
        lessThan(tester.getRect(find.text('Check for updates')).top),
      );
      await closeView(tester, d);
    },
    // A dev run's own data folder shows no Start at login (it starts the
    // usual folder's daemon).
    skip: Platform.environment.containsKey('NUSHI_DATA'),
    variant: onMac,
  );
}

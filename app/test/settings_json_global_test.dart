// Settings' one Settings and JSON (ADR 0166): beside Close on every page,
// at one place at any width, still as it's pressed; JSON muted with a
// restart mark with a daemon before the file's text calls; and working
// once an older daemon's update links, the app's preferences moved into
// the file. The rows and the JSON view end under the segments' right
// edge. Renders at 1700, 1100 and 720
// (`make renders TEST=test/settings_json_global_test.dart`).
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/controls/controls.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/main.dart';
import 'package:nushi/settings/settings.dart';
import 'package:nushi/settings/settings_file.dart';
import 'package:nushi/settings/settings_json.dart';
import 'package:nushi/settings/settings_json_view.dart';
import 'package:nushi/settings/settings_rows.dart';

import 'fake_app_install.dart';
import 'fake_daemon.dart';
import 'harness.dart';
import 'settings_harness.dart';
import 'settings_json_harness.dart';
import 'shown_source.dart' show flushWork;

const _sizes = [
  (Size(1700, 1000), 1700),
  (Size(1100, 900), 1100),
  (Size(720, 900), 720),
];

final Finder _modal = find.byKey(const ValueKey('settings-modal'));

/// Every word and icon in Settings' pages (not the nav), but the
/// toggle's own: none may be under it.
Iterable<Rect> _pageInk(WidgetTester tester) {
  final mine = find
      .descendant(of: jsonToggle, matching: find.byType(RichText))
      .evaluate()
      .map((e) => e.widget)
      .toSet();
  return find
      .descendant(of: _modal, matching: find.byType(RichText))
      .evaluate()
      .where((e) => !mine.contains(e.widget))
      .map((e) => tester.getRect(find.byWidget(e.widget)))
      .where((r) => r.left >= tester.getRect(_modal).left + 200);
}

void main() {
  setUpAll(loadFonts);

  for (final (size, w) in _sizes) {
    testWidgets('Settings and JSON is at one place on every page, clear of '
        "each title's actions, and stays as it's pressed, $w", (tester) async {
      final d = await jsonApp(tester, settingsFake(), size: size);
      final at = tester.getRect(jsonToggle);
      for (final s in SettingsSection.values) {
        d.openSettings(section: s);
        await tester.pumpAndSettle();
        expect(tester.takeException(), isNull, reason: s.name);
        expect(tester.getRect(jsonToggle), at, reason: s.name);
        for (final r in _pageInk(tester)) {
          expect(r.overlaps(at), isFalse, reason: '${s.name}: $r');
        }
        expectTextInside(tester, size.width);
      }

      // JSON picked on a page that had no button: the file shows, no page
      // is picked, and Settings goes back there, all at one place.
      d.openSettings(section: SettingsSection.agents);
      await tester.pumpAndSettle();
      await openJson(tester);
      expect(find.byType(SettingsJsonView), findsOneWidget);
      expect(tester.widget<Segmented<bool>>(jsonToggle).value, isTrue);
      expect(tester.getRect(jsonToggle), at);
      for (final s in SettingsSection.values) {
        final row = tester.widget<Tap>(
          find.byKey(ValueKey('settings-nav-${s.name}')),
        );
        expect(row.selected, isFalse, reason: s.name);
      }
      for (final r in _pageInk(tester)) {
        expect(r.overlaps(at), isFalse, reason: 'the JSON view: $r');
      }
      await tester.tap(rowsPick);
      await tester.pumpAndSettle();
      expect(find.byType(SettingsJsonView), findsNothing);
      expect(d.settingsOpen?.section, SettingsSection.agents);
      expect(tester.getRect(jsonToggle), at);
      expect(
        tester.widget<Tap>(find.byKey(const ValueKey('settings-nav-agents'))),
        isA<Tap>().having((t) => t.selected, 'selected', isTrue),
      );

      // A page picked in the list while the file shows goes to its rows.
      await openJson(tester);
      await tester.tap(find.byKey(const ValueKey('settings-nav-terminal')));
      await tester.pumpAndSettle();
      expect(find.byType(SettingsJsonView), findsNothing);
      expect(d.settingsOpen?.section, SettingsSection.terminal);
      await closeView(tester, d);
    }, variant: onMac);
  }

  for (final (size, w) in _sizes) {
    testWidgets('a daemon before the text calls: Settings and JSON is in '
        'its place, faded, and a press on JSON says to restart the daemon, '
        "with the update bar's Restart now, $w", (tester) async {
      Future<(Daemon, Rect)> app(FakeDaemon fake) async {
        final d = await jsonApp(tester, fake, size: size);
        return (d, tester.getRect(jsonToggle));
      }

      final (now, at) = await app(settingsFake());
      await closeView(tester, now);

      fakeInstall.daemon = '/Applications/Nushi.app/nushid';
      settingsMoved.value = true;
      viewport(tester, size);
      final older = settingsFake()
        // A turn running: Restart now asks before it stops it.
        ..chats.add(
          chat(
            'a',
            'claude',
            'Fix the login redirect',
            status: ChatStatus(busy: true),
          ),
        )
        ..on(
          (input) => input is PingRequest
              ? PingResponse(apiVersion: settingsJsonApi - 1, build: 'old')
              : null,
        );
      final d = await older.connect(tester)
        // An update waiting for the daemon to restart into the new one.
        ..bundled = 'new'
        ..openSettings(section: SettingsSection.general);
      await tester.pumpWidget(NushiApp(daemon: d));
      await tester.pumpAndSettle();
      // In its place: its right edge and its line kept, JSON's restart
      // mark adding to its left.
      final off = tester.getRect(jsonToggle);
      expect((off.right, off.top, off.bottom), (at.right, at.top, at.bottom));
      // Settings as ever; JSON muted, with a restart mark after it.
      final segments = tester.widget<Segmented<bool>>(jsonToggle);
      expect(segments.value, isFalse);
      expect(segments.waits, {true: Icons.restart_alt});
      expect(
        find.descendant(
          of: jsonToggle,
          matching: find.byIcon(Icons.restart_alt),
        ),
        findsOne,
      );
      for (final r in _pageInk(tester)) {
        expect(r.overlaps(off), isFalse, reason: '$r');
      }
      await render(tester, find.byType(NushiApp), 'settings_global_older_$w');

      await tester.tap(jsonPick);
      await tester.pumpAndSettle();
      expect(find.byType(SettingsJsonView), findsNothing);
      expect(
        find.text("Restart Nushi's daemon to edit settings as JSON."),
        findsOne,
      );
      expect(
        find.text('Nushi will update its daemon when the chats are idle.'),
        findsWidgets,
      );
      expectTextInside(tester, size.width);
      // Under the segments, ending under their right edge: inside Settings.
      final menu = tester.getRect(
        find
            .ancestor(
              of: find.text('Restart now').last,
              matching: find.byType(Material),
            )
            .first,
      );
      expect(menu.right, lessThanOrEqualTo(tester.getRect(jsonToggle).right));
      expect(menu.right, lessThanOrEqualTo(tester.getRect(_modal).right));
      await render(
        tester,
        find.byType(NushiApp),
        'settings_global_older_menu_$w',
      );
      await tester.tap(find.text('Restart now').last);
      await tester.pumpAndSettle();
      // The update bar's restart: it asks before it stops the chats.
      expect(find.text('Restart the daemon?'), findsOne);
      await tester.tap(find.text('Cancel'));
      await tester.pumpAndSettle();
      expect(fakeInstall.stopped, isEmpty);
      await closeView(tester, d);
    }, variant: onMac);
  }

  testWidgets("updating from a daemon before the file: the app's "
      'preferences move in at the first link, and JSON works, '
      'with no restart of the app', (tester) async {
    // A release before the settings file (0.68.0's API) ran last: its
    // app.json has a changed preference, and no move made.
    var api = settingsFileApi - 1;
    var build = 'old';
    final fake = settingsFake()
      ..on(
        (input) => input is PingRequest
            ? PingResponse(apiVersion: api, build: build)
            : null,
      );
    vimKeys.value = true;
    expect(settingsMoved.value, isFalse);
    viewport(tester, const Size(1700, 1000));
    final d = await fake.connect(tester)
      // The new app's own daemon, which the old one restarts into.
      ..bundled = 'new'
      ..openSettings(section: SettingsSection.general);
    await tester.pumpWidget(NushiApp(daemon: d));
    await tester.pumpAndSettle();
    expect(find.text('Sleep idle chats'), findsOne, reason: 'Settings shows');
    expect(jsonToggle, findsOne, reason: 'there, faded');
    await tester.tap(jsonPick);
    await tester.pumpAndSettle();
    expect(find.byType(SettingsJsonView), findsNothing);
    expect(find.textContaining("Restart Nushi's daemon"), findsOne);
    // Shut by a click on the page, Settings left open.
    await tester.tapAt(tester.getCenter(find.text('Notifications')));
    await tester.pumpAndSettle();
    expect(find.textContaining("Restart Nushi's daemon"), findsNothing);
    expect(d.settingsOpen, isNotNull);
    expect(fake.calls.whereType<WatchSettingsRequest>(), isEmpty);

    // The update's own restart of the daemon: the new one answers.
    fake.down = true;
    await tester.pump(const Duration(seconds: 2));
    (api, build) = (apiVersion, 'new');
    fake.down = false;
    await tester.pump(const Duration(seconds: 2));
    await tester.pumpAndSettle();
    expect(
      [
        for (final r in fake.settingsEdits)
          for (final e in r.edits) (e.key, e.value, e.ifMissing),
      ],
      [('vim.enable', 'true', true)],
    );
    expect(settingsMoved.value, isTrue);
    expect(
      tester.widget<Segmented<bool>>(jsonToggle).waits,
      isEmpty,
      reason: 'it works now',
    );
    await openJson(tester);
    expect(find.byType(SettingsJsonView), findsOneWidget);
    await closeView(tester, d);
  }, variant: onMac);

  for (final (_, w) in _sizes) {
    testWidgets("a page scrolls under its title's line: the title and "
        'Settings and JSON stay, and no row shows over the line, $w', (
      tester,
    ) async {
      // Short, so both pages scroll at either width.
      final d = await jsonApp(tester, settingsFake(), size: Size(w * 1.0, 560));
      for (final (s, title, row) in [
        (SettingsSection.general, 'General', 'Enter starts a new line'),
        (SettingsSection.mcp, 'MCP servers', 'Yours, in every folder.'),
      ]) {
        d.openSettings(section: s);
        await tester.pumpAndSettle();
        final name = find.descendant(
          of: find.byType(SettingsPage),
          matching: find.text(title),
        );
        final at = (tester.getRect(name), tester.getRect(jsonToggle));
        final strip = tester.getRect(
          find.byKey(const ValueKey('settings-head-edge')),
        );
        final list = find
            .descendant(
              of: find.byType(SettingsPage),
              matching: find.byType(Scrollable),
            )
            .first;
        // The list's clip starts under the line: nothing in it shows over.
        expect(tester.getRect(list).top, strip.bottom, reason: s.name);
        expect(at.$2.bottom, lessThanOrEqualTo(strip.bottom));
        final before = tester.getRect(find.text(row));
        await tester.drag(find.text(row), const Offset(0, -160));
        await tester.pumpAndSettle();
        expect(
          tester.getRect(find.text(row)).top,
          lessThan(before.top),
          reason: '${s.name} scrolled',
        );
        expect((tester.getRect(name), tester.getRect(jsonToggle)), at);
        expect(tester.getRect(list).top, strip.bottom);
      }
      await closeView(tester, d);
    }, variant: onMac);
  }

  for (final (size, w) in _sizes) {
    Future<void> shot(WidgetTester tester, String name) async {
      await flushWork(tester);
      expect(tester.takeException(), isNull);
      expectTextInside(tester, size.width);
      await render(tester, find.byType(NushiApp), 'settings_global_${name}_$w');
    }

    testWidgets('renders the rows, the JSON view, Unsaved and a toast, $w', (
      tester,
    ) async {
      final fake = fakeWithSize();
      final d = await jsonApp(tester, fake, size: size);
      // Every page ends under the segments' right edge: no empty band
      // at the right of the rows, and no jump to the JSON view's edge.
      final edge = tester.getRect(jsonToggle).right;
      expect(tester.getRect(find.byType(SettingsGroup).first).right, edge);
      await shot(tester, 'general');
      // Scrolled: the rows go under the title's line, cut at its edge.
      await tester.drag(find.text('Notifications'), const Offset(0, -160));
      await tester.pumpAndSettle();
      await shot(tester, 'general_scrolled');
      d.openSettings(section: SettingsSection.agents);
      await tester.pumpAndSettle();
      await shot(tester, 'agents');
      d.openSettings(section: SettingsSection.mcp);
      await tester.pumpAndSettle();
      await shot(tester, 'mcp');
      await tester.drag(find.text('Project'), const Offset(0, -160));
      await tester.pumpAndSettle();
      await shot(tester, 'mcp_scrolled');
      await openJson(tester);
      // The editor uses the page's width: the bar's Save and the editor's
      // edge under the segments' right edge, as the rows end.
      expect(tester.getRect(jsonSave).right, edge);
      expect(
        tester.getRect(find.byKey(const ValueKey('settings-json-box'))).right,
        edge,
      );
      await shot(tester, 'json');
      await typeInJson(tester, d, 2, '"vim.enable": true, ');
      await shot(tester, 'json_unsaved');
      // A move the user didn't make keeps the edits: said beside JSON.
      d.openSettings(section: SettingsSection.general);
      await tester.pumpAndSettle();
      expect(find.byKey(const ValueKey('settings-json-kept')), findsOne);
      await shot(tester, 'kept_unsaved');

      // A toast at the top, over the window: clear of the button at 1700.
      fake
        ..settingsBrokenAt = 4
        ..settingsChanged();
      await tester.pump();
      await tester.pumpAndSettle();
      final toast = find.text(
        'settings.json has an error on line 4, so the last good settings '
        'are used',
      );
      expect(toast, findsOne);
      if (w == 1700) {
        expect(
          tester.getRect(toast).overlaps(tester.getRect(jsonToggle)),
          isFalse,
        );
      }
      await shot(tester, 'toast');
      await closeView(tester, d);
    }, variant: onMac);
  }
}

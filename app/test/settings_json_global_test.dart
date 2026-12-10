// Settings' one Edit as JSON (ADR 0166): beside Close on every page, at
// one place at any width, still as it's pressed; absent with a daemon
// before the file's text calls; and there once an older daemon's update
// links, the app's preferences moved into the file. Renders at 1700 and
// 720 (`make renders TEST=test/settings_json_global_test.dart`).
import 'dart:math';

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
import 'package:nushi/settings/settings_nav.dart';
import 'package:nushi/settings/settings_rows.dart';
import 'package:nushi/settings/settings_view.dart';

import 'fake_daemon.dart';
import 'harness.dart';
import 'settings_harness.dart';
import 'settings_json_harness.dart';
import 'shown_source.dart' show flushWork;

const _sizes = [(Size(1700, 1000), 1700), (Size(720, 900), 720)];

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
    testWidgets('Edit as JSON is at one place on every page, clear of '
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

      // Pressed on a page that had no button: the file shows, no page is
      // picked, and Show rows goes back there, all at one place.
      d.openSettings(section: SettingsSection.agents);
      await tester.pumpAndSettle();
      await openJson(tester);
      expect(find.byType(SettingsJsonView), findsOneWidget);
      expect(find.text('Show rows'), findsOneWidget);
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
      await tester.tap(jsonToggle);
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
    testWidgets('a daemon before the text calls has no Edit as JSON, and '
        "the title's line keeps its room as before, $w", (tester) async {
      settingsMoved.value = true;
      final fake = settingsFake()
        ..on(
          (input) => input is PingRequest
              ? PingResponse(apiVersion: settingsJsonApi - 1)
              : null,
        );
      final d = await fake.connect(tester);
      await pumpSettings(tester, d, SettingsSection.mcp, size: size);
      expect(jsonToggle, findsNothing);
      final view = tester.getRect(find.byType(SettingsView));
      final page = view.width - SettingsNav.width;
      final end =
          view.right - max(SettingsPage.closeRoom, SettingsPage.right(page));
      final title = tester.getRect(find.text('MCP servers').last);
      final add = tester.getRect(find.text('Add server'));
      if (w == 720) {
        // Narrow: the actions under the title, which runs to the end.
        expect(title.right, end);
        expect(add.top, greaterThan(title.bottom));
      } else {
        expect(add.right, lessThanOrEqualTo(end));
        expect(add.right, greaterThan(end - 20), reason: 'at the end');
        expect(add.center.dy, closeTo(title.center.dy, 1));
      }
      expect(
        tester
            .getRect(
              find.ancestor(
                of: find.byIcon(Icons.close),
                matching: find.byType(IconTap),
              ),
            )
            .centerRight,
        view.topRight +
            const Offset(
              -SettingsPage.closeInset,
              SettingsPage.titleTop + SettingsPage.titleHeight / 2,
            ),
      );
      await closeView(tester, d);
    }, variant: onMac);
  }

  testWidgets("updating from a daemon before the file: the app's "
      'preferences move in at the first link, and Edit as JSON shows, '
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
    expect(jsonToggle, findsNothing);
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
    expect(jsonToggle, findsOneWidget);
    await openJson(tester);
    expect(find.byType(SettingsJsonView), findsOneWidget);
    await closeView(tester, d);
  }, variant: onMac);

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
      await shot(tester, 'general');
      d.openSettings(section: SettingsSection.agents);
      await tester.pumpAndSettle();
      await shot(tester, 'agents');
      d.openSettings(section: SettingsSection.mcp);
      await tester.pumpAndSettle();
      await shot(tester, 'mcp');
      await openJson(tester);
      await shot(tester, 'json');
      await typeInJson(tester, d, 2, '"vim.enable": true, ');
      await shot(tester, 'json_unsaved');
      // A move the user didn't make keeps the edits: said by the button.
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

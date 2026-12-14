import 'dart:async';

import 'package:fixnum/fixnum.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/chats/panel_widgets.dart';
import 'package:nushi/controls/controls.dart' show Button;
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/main.dart';

import 'details_rail_fixture.dart';
import 'fake_daemon.dart' show loadFonts;
import 'harness.dart';

/// What /context says of a long chat on a 500k window, with the window
/// chosen: the full report's categories and lists, and [auto].
GetContextUsageResponse _context(AutoCompact auto) => GetContextUsageResponse(
  categories: reportCategories,
  lists: reportLists,
  autoCompact: auto,
);

final _chosen = AutoCompact(
  enabled: true,
  window: Int64(500000),
  autoWindow: Int64(400000),
);

/// The Context card, by its header's line.
Finder get _contextCard => find
    .ancestor(
      of: inRail(find.text('29% used')),
      matching: find.byType(PanelWidget),
    )
    .first;

// The Context card's auto-compact row, closed and its menu open, to look
// at (NUSHI_RENDERS); the golden of the card is in auto_compact_test.dart.
// Under 1000 wide the details hide, so 1000 is the narrowest the card
// shows; 720 shows the window without it.
void main() {
  setUpAll(loadFonts);
  rendersOnly();

  for (final (name, brightness) in [
    ('dark', Brightness.dark),
    ('light', Brightness.light),
  ]) {
    for (final width in [1700.0, 1000.0, 720.0]) {
      for (final open in [false, true]) {
        if (width == 720 && open) continue; // no card to open it in
        final state = open ? 'open' : 'closed';
        renderTest('render: Context, auto-compact $state, '
            '${width.toInt()} wide, $name', (tester) async {
          final (d, _) = await railApp(
            tester,
            size: Size(width, 1000),
            brightness: brightness,
            context: _context(_chosen),
            usage: Usage(
              contextUsed: Int64(143300),
              contextSize: Int64(500000),
            ),
            commands: const ['compact', 'autocompact'],
          );
          if (width >= 1000) {
            expect(inRail(find.text('Auto-compact at')), findsOne);
            if (open) {
              await tester.tap(inRail(find.widgetWithText(Button, '500k')));
              await tester.pumpAndSettle();
            }
          }
          final file = 'context_autocompact_${state}_${width.toInt()}_$name';
          await render(tester, find.byType(NushiApp), file);
          if (width == 1700) await _renderCard(tester, '${file}_card');
          await closeView(tester, d);
        }, variant: onMac);
      }
    }

    // The row's other states, at 1700: its card, with the menu when open.
    for (final (state, auto, show) in _states) {
      renderTest('render: Context, auto-compact $state, $name', (tester) async {
        final (d, _) = await railApp(
          tester,
          brightness: brightness,
          context: _context(auto),
          usage: Usage(contextUsed: Int64(143300), contextSize: Int64(500000)),
          commands: const ['compact', 'autocompact'],
          asleep: state == 'asleep',
          also: (input) => switch (input) {
            // The window still being asked.
            GetContextUsageRequest() when state == 'skeleton' =>
              Completer<GetContextUsageResponse>().future,
            _ => null,
          },
        );
        await show(tester);
        await _renderCard(tester, 'context_autocompact_${state}_1700_$name');
        await closeView(tester, d);
      }, variant: onMac);
    }
  }
}

/// The Context card as it shows, and the menu over it when one is open.
Future<void> _renderCard(WidgetTester tester, String file) async {
  var rect = tester.getRect(_contextCard);
  final menu = find.byType(MenuItemButton);
  if (menu.evaluate().isNotEmpty) {
    for (final e in menu.evaluate()) {
      rect = rect.expandToInclude(
        tester.getRect(find.byElementPredicate((x) => x == e)),
      );
    }
  }
  await render(tester, find.byType(NushiApp), file, crop: rect.inflate(12));
}

/// Opens the menu of the button reading [label].
Future<void> Function(WidgetTester) _open(String label) => (tester) async {
  await tester.tap(inRail(find.widgetWithText(Button, label)));
  await tester.pumpAndSettle();
};

Future<void> _nothing(WidgetTester tester) async {}

/// Each state: its name, the window Claude reports, and what is done
/// before the card is drawn.
final _states = <(String, AutoCompact, Future<void> Function(WidgetTester))>[
  (
    'picking',
    _chosen,
    (tester) async {
      await _open('500k')(tester);
      await tester.tap(find.text('300k').last);
      await tester.pump();
      await tester.pump();
    },
  ),
  ('skeleton', _chosen, _nothing),
  ('asleep', _chosen, _nothing),
  (
    'env',
    AutoCompact(enabled: true, window: Int64(250000), fixedBy: 'env'),
    _nothing,
  ),
  ('off', AutoCompact(window: Int64(500000)), _nothing),
  (
    'small',
    AutoCompact(
      enabled: true,
      window: Int64(200000),
      auto: true,
      autoWindow: Int64(200000),
      limit: Int64(200000),
    ),
    _nothing,
  ),
  (
    'custom_open',
    AutoCompact(
      enabled: true,
      window: Int64(250000),
      autoWindow: Int64(400000),
    ),
    _open('250k'),
  ),
];

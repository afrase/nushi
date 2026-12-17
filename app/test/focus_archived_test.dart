import 'package:connectrpc/connect.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/actions/app_actions.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/main.dart';

import 'fake_daemon.dart';
import 'harness.dart';

// An archived focus chat (a side chat of the assistant's on a To do item)
// stays archived: the daemon refuses its unarchive, so the app offers
// none and its read-only bar says how it opens again. A plain archived
// chat keeps Unarchive.

const _note = 'todo/2026-12-15-order-seed-trays.md';

Future<Daemon> _open(WidgetTester tester, String id) async {
  viewport(tester, const Size(1700, 900));
  final d = await FakeDaemon([
    chat('f', 'claude', 'To do: Order seed trays')
      ..archived = true
      ..todo = _note,
    chat('z', 'claude', 'Proof the rye starter')..archived = true,
  ]).connect(tester);
  d.select(id);
  await tester.pumpWidget(NushiApp(daemon: d));
  await tester.pumpAndSettle();
  return d;
}

bool _unarchive(WidgetTester tester, Daemon d) => appActions(
  tester.element(find.byType(Scaffold).first),
  d,
).singleWhere((a) => a.act == Act.unarchive).enabled;

void main() {
  testWidgets('an archived focus chat offers no Unarchive and says why', (
    tester,
  ) async {
    final d = await _open(tester, 'f');
    expect(_unarchive(tester, d), isFalse);
    expect(
      find.text(
        'Archived focus chat. Chat about this on its To do item '
        'opens it again.',
      ),
      findsOneWidget,
    );
    expect(find.widgetWithText(Button, 'Unarchive'), findsNothing);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a plain archived chat keeps Unarchive', (tester) async {
    final d = await _open(tester, 'z');
    expect(_unarchive(tester, d), isTrue);
    expect(find.widgetWithText(Button, 'Unarchive'), findsOneWidget);
    await closeView(tester, d);
  }, variant: onMac);

  // A plain side chat of the assistant's has no field the app reads, so
  // its bar keeps Unarchive; the daemon's refusal is the press's toast.
  testWidgets('a refused Unarchive in the bar says why', (tester) async {
    viewport(tester, const Size(1700, 900));
    const why =
        "a side chat of the assistant's chat stays archived: a focus chat "
        'opens again from its To do item';
    final fake =
        FakeDaemon([
          chat('s', 'claude', 'Proof the rye starter')..archived = true,
        ])..on(
          (input) => input is ArchiveChatRequest
              ? throw ConnectException(Code.failedPrecondition, why)
              : null,
        );
    final d = await fake.connect(tester);
    d.select('s');
    await tester.pumpWidget(NushiApp(daemon: d));
    await tester.pumpAndSettle();
    await tester.tap(find.widgetWithText(Button, 'Unarchive'));
    await tester.pumpAndSettle();
    expect(find.textContaining('stays archived'), findsOneWidget);
    await closeView(tester, d);
  }, variant: onMac);
}

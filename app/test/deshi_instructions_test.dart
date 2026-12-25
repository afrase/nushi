// Settings › Model providers › Instructions: Nushi's part to read, the
// user's own text to edit, kept as the setting deshi.instructions.
import 'dart:async';
import 'dart:convert';

import 'package:connectrpc/connect.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/connections/deshi_instructions.dart';
import 'package:nushi/controls/skeleton.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/main.dart';
import 'package:nushi/motion/disclosure.dart';
import 'package:nushi/settings/settings_file.dart';

import 'connections_fixture.dart';
import 'fake_daemon.dart';
import 'harness.dart';
import 'settings_harness.dart';

const _id = 'deshi.instructions';
const ValueKey<String> _own = ValueKey('deshi-instructions-own');
const ValueKey<String> _fold = ValueKey('deshi-instructions-fold');
const ValueKey<String> _changed = ValueKey(
  'setting-changed deshi.instructions',
);

/// The page with the user's text [own] in the settings file.
Future<(FakeDaemon, Daemon)> _page(
  WidgetTester tester, {
  String own = '',
}) async {
  final fake = settingsFake();
  fake.answer = FakeConnections(bakeryAndGarden()).over(fake.answer);
  if (own.isNotEmpty) fake.settingsValues[_id] = jsonEncode(own);
  final d = await fake.connect(tester);
  await _show(tester, d);
  return (fake, d);
}

Future<void> _show(WidgetTester tester, Daemon d) => pumpSettings(
  tester,
  d,
  SettingsSection.connections,
  size: const Size(1000, 1400),
);

String _text(WidgetTester tester) =>
    tester.widget<TextField>(find.byKey(_own)).controller!.text;

bool _canSave(WidgetTester tester) =>
    tester.widget<Button>(buttonLabeled('Save')).onPressed != null;

void main() {
  setUpAll(loadFonts);

  testWidgets("Nushi's part is folded and only to read", (tester) async {
    final (_, d) = await _page(tester);
    bool open() => tester
        .widget<Disclosure>(
          find.descendant(
            of: find.byType(DeshiInstructions),
            matching: find.byType(Disclosure),
          ),
        )
        .open;
    expect(open(), isFalse);
    expect(find.textContaining('new Deshi chats'), findsOne);
    final button = find.byKey(_fold);
    final at = tester.getRect(button);
    await tester.tap(button);
    await tester.pumpAndSettle();
    expect(open(), isTrue);
    expect(find.textContaining('This chat runs in Nushi'), findsOne);
    expect(tester.getRect(button), at);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('the own text is saved by a press, lines and all, and taken '
      'out of the file once it is empty', (tester) async {
    final (fake, d) = await _page(tester);
    expect(_canSave(tester), isFalse);
    await tester.enterText(find.byKey(_own), 'Weigh the flour.\nTwice.');
    await tester.pump(settingsWriteAfterTyping * 2);
    expect(fake.settingsEdits, isEmpty, reason: 'only typed yet');
    expect(find.byKey(_changed), findsNothing);
    await tester.tap(buttonLabeled('Save'));
    await tester.pumpAndSettle();
    expect(fake.settingsValues[_id], r'"Weigh the flour.\nTwice."');
    expect(find.text('Saved'), findsOne);
    expect(find.byKey(_changed), findsOne);
    expect(_canSave(tester), isFalse);

    await tester.enterText(find.byKey(_own), ' ');
    await tester.pump();
    expect(find.text('Saved'), findsNothing);
    await tester.tap(buttonLabeled('Save'));
    await tester.pumpAndSettle();
    expect(fake.settingsValues, isNot(contains(_id)));
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('it follows the file, but never over what is being typed, '
      'which is there again with the page', (tester) async {
    final (fake, d) = await _page(tester, own: 'Weigh the flour.');
    expect(_text(tester), 'Weigh the flour.');
    fake.settingsValues[_id] = '"Sift it."';
    fake.settingsChanged();
    await tester.pumpAndSettle();
    expect(_text(tester), 'Sift it.');

    await tester.enterText(find.byKey(_own), 'Sift it twice');
    fake.settingsValues[_id] = '"Bake at noon."';
    fake.settingsChanged();
    await tester.pumpAndSettle();
    expect(_text(tester), 'Sift it twice');

    await pumpSettings(tester, d, SettingsSection.logs);
    await _show(tester, d);
    expect(_text(tester), 'Sift it twice');
    await tester.tap(buttonLabeled('Cancel'));
    await tester.pumpAndSettle();
    expect(_text(tester), 'Bake at noon.');
    expect(_canSave(tester), isFalse);
    expect(buttonLabeled('Cancel'), findsNothing);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('one too long says so and is not sent', (tester) async {
    final (fake, d) = await _page(tester);
    // Counted as the daemon counts, a pretzel once.
    await tester.enterText(find.byKey(_own), '🥨' * 8000);
    await tester.pump();
    expect(_canSave(tester), isTrue);
    await tester.enterText(find.byKey(_own), '🥨' * 8001);
    await tester.pump();
    expect(find.text('Too long: 8001 of 8000 characters.'), findsOne);
    expect(_canSave(tester), isFalse);
    expect(fake.settingsEdits, isEmpty);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a file that refuses it leaves the text in the box', (
    tester,
  ) async {
    final (fake, d) = await _page(tester);
    await tester.enterText(find.byKey(_own), 'Weigh the flour.');
    await tester.pump();
    final rest = fake.answer;
    fake.answer = (input) => input is EditSettingsRequest
        ? throw ConnectException(
            Code.failedPrecondition,
            "settings.json has an error on line 4, so it wasn't changed",
          )
        : rest?.call(input);
    await tester.tap(buttonLabeled('Save'));
    await tester.pumpAndSettle();
    expect(_text(tester), 'Weigh the flour.');
    expect(find.text('Saved'), findsNothing);
    expect(_canSave(tester), isTrue);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a daemon from before it says to restart, and the providers '
      'are there', (tester) async {
    final fake = settingsFake();
    final c = FakeConnections(bakeryAndGarden());
    final rest = fake.answer;
    fake.answer = (input) => input is PingRequest
        ? PingResponse(apiVersion: deshiPromptApi - 1)
        : c.answer(input) ?? rest?.call(input);
    final d = await fake.connect(tester);
    await _show(tester, d);
    expect(
      find.text(
        "Restart Nushi's daemon to give Deshi instructions of your own.",
      ),
      findsOne,
    );
    expect(find.byKey(_own), findsNothing);
    expect(saying('bakery', .connected), findsOne);
    await closeView(tester, d);
  }, variant: onMac);

  for (final (sizeName, size) in const [
    ('1700', Size(1700, 1100)),
    ('720', Size(720, 1100)),
  ]) {
    for (final b in Brightness.values) {
      renderTest('looks: $sizeName, ${b.name}', (tester) async {
        final fake = settingsFake();
        final c = FakeConnections(bakeryAndGarden());
        final list = Completer<Object?>();
        final rest = fake.answer;
        fake.answer = (input) => input is ListConnectionsRequest
            ? list.future
            : c.answer(input) ?? rest?.call(input);
        final d = await pumpSettingsApp(
          tester,
          fake,
          SettingsSection.connections,
          size: size,
          brightness: b,
        );
        Future<void> look(String state) => render(
          tester,
          find.byType(NushiApp),
          'instructions_${state}_${sizeName}_${b.name}',
        );
        await tester.pump(const Duration(seconds: 1));
        expect(find.byType(Shimmer), findsWidgets);
        await look('loading');
        list.complete(c.answer(ListConnectionsRequest()));
        await tester.pumpAndSettle();
        await look('none');
        await tapInSight(tester, find.byKey(_fold));
        await tester.enterText(
          find.byKey(_own),
          'Answer in British English.\n\nThe bakery opens at six: never '
          'restart its site between six and noon.',
        );
        await tester.pumpAndSettle();
        await look('typed');
        await tapInSight(tester, buttonLabeled('Save'));
        await look('saved');
        await tester.enterText(find.byKey(_own), 'Weigh it. ' * 801);
        await tester.pumpAndSettle();
        await look('long');
        await closeView(tester, d);
      }, variant: onMac);

      renderTest('looks, an older daemon: $sizeName, ${b.name}', (
        tester,
      ) async {
        final fake = settingsFake();
        final c = FakeConnections(bakeryAndGarden());
        fake.answer = c.over(fake.answer);
        final d = await pumpSettingsApp(
          tester,
          fake,
          SettingsSection.connections,
          size: size,
          brightness: b,
        );
        // The app bundles a newer one, whose turn comes when all is idle.
        d.bundled = '7-2000';
        final rest = fake.answer;
        fake.answer = (input) => switch (input) {
          PingRequest() => PingResponse(
            apiVersion: deshiPromptApi - 1,
            build: '7-1000',
          ),
          RestartWhenIdleRequest() => RestartWhenIdleResponse(),
          _ => rest?.call(input),
        };
        await d.ping();
        await tester.pumpAndSettle();
        await render(
          tester,
          find.byType(NushiApp),
          'instructions_older_${sizeName}_${b.name}',
        );
        await closeView(tester, d);
      }, variant: onMac);
    }
  }
}

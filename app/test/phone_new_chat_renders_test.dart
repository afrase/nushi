// The phone's New chat screen drawn: what it opens on in light and dark,
// a folder picked out of sight, a path typed over the keyboard, a start
// under way and one that failed, a folder's code, and the edges (a small
// phone, large text, on its side).
import 'dart:async';

import 'package:connectrpc/connect.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/controls/settled.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/phone/phone_app.dart';

import 'fake_daemon.dart';
import 'harness.dart';
import 'new_chat_fixture.dart';

Future<void> _draw(WidgetTester tester, String name) =>
    render(tester, find.byType(PhoneApp), 'phone_new_chat_$name');

Future<void> _type(WidgetTester tester) async {
  await tester.ensureVisible(find.byType(TextField));
  await tester.pumpAndSettle();
  await tester.showKeyboard(find.byType(TextField));
  await tester.enterText(find.byType(TextField), '/Users/me/orchard/pears');
  await tester.pumpAndSettle();
}

void main() {
  setUpAll(loadFonts);

  final (size: usual, insets: safe) = iPhones['390']!;
  for (final b in Brightness.values) {
    renderTest('New chat, ${b.name}', (tester) async {
      final phone = await openNewChat(
        tester,
        FakeDaemon(manyFolders()),
        size: usual,
        insets: safe,
        brightness: b,
      );
      await _draw(tester, '390_${b.name}');
      await tester.tap(find.text('7 more agents'));
      await tester.pumpAndSettle();
      await _draw(tester, 'agents_${b.name}');
      await tester.ensureVisible(find.text('3 more folders'));
      await tester.pumpAndSettle();
      await tester.tap(find.text('3 more folders'));
      await tester.pumpAndSettle();
      await pickRow(tester, 'dahlias');
      await _draw(tester, 'folders_${b.name}');
      await _type(tester);
      await keyboardUp(tester, phone, 0.4);
      await _draw(tester, 'typed_${b.name}');
      await endPhone(tester, phone);
    });
  }

  renderTest('New chat, starting and failed', (tester) async {
    final held = Completer<StartChatResponse>();
    final fake = FakeDaemon(manyFolders())
      ..on((input) => input is StartChatRequest ? held.future : null);
    fake.agents.firstWhere((a) => a.name == 'codex')
      ..ready = false
      ..problem = 'Codex isn’t signed in. Sign in on your computer.';
    final phone = await openNewChat(tester, fake, size: usual, insets: safe);
    await tester.tap(find.text('Start chat'));
    await tester.pump(const Duration(milliseconds: 400));
    await _draw(tester, 'starting');
    held.completeError(
      ConnectException(Code.unavailable, 'the agent stopped as it started'),
    );
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 400));
    await _draw(tester, 'failed');
    await endPhone(tester, phone, wait: const Duration(seconds: 9));
  });

  // What an agent said as it stopped, more than fits.
  final long = [for (var i = 1; i <= 30; i++) 'line $i of what the agent said']
      .join('\n');
  for (final (name, size, insets, scale, keyboard) in [
    ('long', usual, safe, 1.0, 0.0),
    ('long_320_x2', const Size(320, 568), EdgeInsets.zero, 2.0, 0.45),
    ('long_side_x2', const Size(844, 390), EdgeInsets.zero, 2.0, 0.52),
  ]) {
    renderTest('New chat, failed at length: $name', (tester) async {
      final fake = FakeDaemon(manyFolders())
        ..on(
          (input) => input is StartChatRequest
              ? throw ConnectException(Code.internal, long)
              : null,
        );
      final phone = await openNewChat(
        tester,
        fake,
        size: size,
        insets: insets,
        scale: scale,
      );
      await keyboardUp(tester, phone, keyboard);
      await tester.pump(Settled.wait);
      await tester.tap(find.text('Start chat'));
      await tester.pumpAndSettle();
      await _draw(tester, 'failed_$name');
      await endPhone(tester, phone);
    });
  }

  for (final (name, size, scale) in [
    ('390', usual, 1.0),
    ('320', const Size(320, 568), 1.0),
    ('320_x2', const Size(320, 568), 2.0),
    ('side', const Size(844, 390), 1.0),
    ('side_x2', const Size(844, 390), 2.0),
  ]) {
    renderTest('New chat, servers to allow: $name', (tester) async {
      final fake = FakeDaemon(manyFolders())
        ..answer = (input) => input is CheckFolderRequest
            ? CheckFolderResponse(key: 'k', runs: folderRuns)
            : null;
      fake.agents = fake.agents
          .where((a) => {'claude', 'deshi'}.contains(a.name))
          .toList();
      final phone = await openNewChat(tester, fake, size: size, scale: scale);
      await pickRow(tester, 'Deshi');
      await tester.tap(find.text('Start chat'));
      await tester.pumpAndSettle();
      await _draw(tester, 'servers_$name');
      await tester.ensureVisible(find.text('Start with them'));
      await tester.pumpAndSettle();
      await _draw(tester, 'servers_${name}_end');
      await endPhone(tester, phone);
    });
  }

  renderTest("New chat, a folder's code", (tester) async {
    final fake = FakeDaemon(manyFolders())
      ..answer = (input) => input is CheckFolderRequest
          ? CheckFolderResponse(key: 'k', runs: folderRuns)
          : null;
    final phone = await openNewChat(tester, fake, size: usual, insets: safe);
    await tester.tap(find.text('Start chat'));
    await tester.pumpAndSettle();
    await _draw(tester, 'trust');
    await endPhone(tester, phone);
  });

  final side = iPhones.values.firstWhere((s) => s.size.width > s.size.height);
  for (final (name, size, insets, scale, keyboard) in [
    ('320', const Size(320, 568), const EdgeInsets.only(top: 20), 1.0, 0.45),
    ('320_x2', const Size(320, 568), const EdgeInsets.only(top: 20), 2.0, 0.45),
    ('390_x1.6', usual, safe, 1.6, 0.4),
    ('side', side.size, side.insets, 1.0, 0.52),
    ('side_x2', side.size, side.insets, 2.0, 0.52),
  ]) {
    renderTest('New chat, $name', (tester) async {
      final phone = await openNewChat(
        tester,
        FakeDaemon(manyFolders()),
        size: size,
        insets: insets,
        scale: scale,
        brightness: .light,
      );
      await _draw(tester, name);
      await _type(tester);
      await keyboardUp(tester, phone, keyboard);
      await _draw(tester, '${name}_typed');
      await endPhone(tester, phone);
    });
  }
}

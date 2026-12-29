// The filter over a long list of models on a phone: it is there to type in
// as the keyboard comes, which folds away the pill the menu hangs from.
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/composer/composer_plus.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/phone/phone.dart';
import 'package:nushi/phone/phone_app.dart';
import 'package:nushi/worktrees/worktree.dart';

import 'fake_daemon.dart';
import 'harness.dart';
import 'phone_chat_fixture.dart';
import 'phone_composer_fixture.dart';

const _seeds = 40;

List<ConfigOption> _config() {
  final options = fernConfig();
  options.last.values.addAll([
    for (var i = 1; i <= _seeds; i++)
      ConfigValue(value: 'seed-$i', name: 'Seed $i'),
  ]);
  return options;
}

final Finder _filter = find.ancestor(
  of: find.text('Filter'),
  matching: find.byType(TextField),
);

EditableTextState _editing(WidgetTester tester) => tester.state(
  find.descendant(of: _filter, matching: find.byType(EditableText)),
);

/// The phone's keyboard, [high].
Future<void> _keyboard(WidgetTester tester, Phone phone, double high) async {
  phone.platform.keyboard.value = high;
  await settled(tester);
}

/// The model's menu from the + while the keyboard is up, else its pill's.
Future<void> _models(
  WidgetTester tester,
  Phone phone, {
  required double up,
}) async {
  if (up > 0) {
    await tester.showKeyboard(boxField);
    await _keyboard(tester, phone, up);
    await tester.tap(find.byType(PlusButton));
    await settled(tester);
    final row = find.textContaining(RegExp('^Model'));
    await tester.ensureVisible(row);
    await settled(tester);
    await tester.tap(row);
    await settled(tester);
    await _keyboard(tester, phone, 0);
  } else {
    await tester.tap(find.text('Fern Large'));
    await settled(tester);
  }
  await tester.tap(find.text('More models'));
  await settled(tester);
}

void main() {
  setUpAll(loadFonts);

  for (final (name, size, insets, keys) in const [
    ('390', Size(390, 844), EdgeInsets.only(top: 47, bottom: 34), 302.0),
    ('375 by 667', Size(375, 667), EdgeInsets.only(top: 20), 260.0),
    ('its side', Size(844, 390), EdgeInsets.fromLTRB(47, 0, 47, 21), 203.0),
  ]) {
    for (final fromPlus in [false, true]) {
      testWidgets('the models narrow as they are typed for, over the '
          'keyboard: $name${fromPlus ? ', from the +' : ''}', (tester) async {
        final (phone, fake) = await openFern(
          tester,
          c: fernChat(status: fernIdle()),
          size: size,
          insets: insets,
        );
        await says(tester, fake, config: _config());
        await _models(tester, phone, up: fromPlus ? keys : 0);

        // It waits for the tap, in which a browser opens the keyboard.
        expect(_editing(tester).widget.focusNode.hasFocus, isFalse);
        await tester.tap(_filter);
        await tester.pump();
        expect(_editing(tester).widget.focusNode.hasFocus, isTrue);
        final field = _editing(tester);
        await _keyboard(tester, phone, keys);
        expect(_editing(tester), same(field));
        expect(field.widget.focusNode.hasFocus, isTrue);
        expect(tester.testTextInput.hasAnyClients, isTrue);

        // All of the list can be reached over the keyboard.
        final edge = size.height - keys;
        final list = find.ancestor(
          of: find.text('Seed 9'),
          matching: find.byType(SingleChildScrollView),
        );
        expect(tester.getRect(list.first).bottom, lessThanOrEqualTo(edge));
        expect(tester.getRect(_filter).top, greaterThanOrEqualTo(insets.top));
        await tester.ensureVisible(find.text('Seed $_seeds'));
        await settled(tester);
        expect(
          tester.getRect(find.text('Seed $_seeds')).bottom,
          lessThanOrEqualTo(edge),
        );

        tester.testTextInput.enterText('seed 37');
        await settled(tester);
        expect(find.text('Seed 9'), findsNothing);
        if (!fromPlus) {
          await render(
            tester,
            find.byType(PhoneApp),
            'phone_filter_${size.width.round()}',
          );
        }

        // The keyboard put away and back leaves it as it was.
        await _keyboard(tester, phone, 0);
        await _keyboard(tester, phone, keys);
        expect(find.text('Seed 37'), findsOne);
        await tester.tap(find.text('Seed 37'));
        await settled(tester);
        expect(
          fake.calls.whereType<SetConfigOptionRequest>().single.value,
          'seed-37',
        );
        expect(_filter, findsNothing);
        await endPhone(tester, phone);
      });
    }
  }

  testWidgets('a search across providers keeps its field over the keyboard', (
    tester,
  ) async {
    final (phone, fake) = await openFern(
      tester,
      c: fernChat(status: fernIdle()),
      insets: iPhones['390']!.insets,
    );
    final options = _config();
    for (final v in options.last.values) {
      v.group = v.value.startsWith('seed-') ? 'market' : 'garden';
    }
    await says(tester, fake, config: options);
    await tester.tap(find.textContaining('Fern Large, garden'));
    await settled(tester);
    final finder = find.ancestor(
      of: find.text('Search models or providers'),
      matching: find.byType(TextField),
    );
    expectTextInside(tester, 390);
    expect(find.text('market').last.hitTestable(), findsOne);
    final field = tester.widget<TextField>(finder);
    expect(field.focusNode!.hasFocus, isFalse);
    await tester.tap(finder);
    await settled(tester);
    await _keyboard(tester, phone, 302);
    expect(field.focusNode!.hasFocus, isTrue);
    tester.testTextInput.enterText('market 37');
    await settled(tester);
    expectTextInside(tester, 390);
    final result = find.text('Seed 37');
    expect(tester.getRect(result).bottom, lessThanOrEqualTo(844 - 302));
    await tester.tap(result);
    await settled(tester);
    expect(
      fake.calls.whereType<SetConfigOptionRequest>().single.value,
      'seed-37',
    );
    await endPhone(tester, phone);
  });

  testWidgets('a new chat’s worktrees narrow over the keyboard too, which '
      'folds their row away', (tester) async {
    const repo = '/Users/me/fernery';
    String place(int i) => '$repo/.worktrees/bed-$i';
    final c = fernChat(status: fernIdle())
      ..folder = repo
      ..clearWorktree();
    final fake = FakeDaemon([c])
      ..chatItems['fern'] = const []
      ..answer = (input) => switch (input) {
        GetFolderStatusRequest() => GetFolderStatusResponse(
          git: true,
          branch: 'main',
          defaultBase: 'main',
        ),
        ListBranchesRequest() => ListBranchesResponse(
          branches: [GitBranch(name: 'main', worktree: repo)],
          worktrees: [
            GitWorktree(path: repo, branch: 'main', main: true, current: true),
            for (var i = 1; i <= 15; i++)
              GitWorktree(path: place(i), branch: 'bed-$i'),
          ],
        ),
        _ => null,
      };
    final phone = await startPhone(tester, fake, still: true);
    phone.opening.value = 'fern';
    await tester.pumpAndSettle();
    await tester.tap(find.text('No worktree'));
    await settled(tester);
    await tester.tap(_filter);
    await tester.pump();
    final field = _editing(tester);
    await _keyboard(tester, phone, 302);
    expect(find.byType(NewChatBar).hitTestable(), findsNothing);
    expect(_editing(tester), same(field));
    expect(field.widget.focusNode.hasFocus, isTrue);
    tester.testTextInput.enterText('bed-12');
    await settled(tester);
    expect(find.textContaining('bed-12'), findsWidgets);
    expect(find.textContaining('bed-3'), findsNothing);
    await endPhone(tester, phone);
  });
}

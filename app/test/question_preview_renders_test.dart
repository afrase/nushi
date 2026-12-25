import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/composer/composer.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/images/images.dart';
import 'package:nushi/main.dart';
import 'package:nushi/phone/phone_app.dart';
import 'package:nushi/transcript/questions/question_card.dart';

import 'deshi_tools_fixture.dart';
import 'fake_daemon.dart';
import 'harness.dart';

/// A question card of Deshi's in a chat, with everything `ask` can send, at
/// the Mac's sizes and the phone's, in both themes.
void main() {
  setUpAll(loadFonts);
  rendersOnly();
  // The look at a file doesn't end on a test's clock.
  final was = imageFileRefusal;
  setUp(() => imageFileRefusal = (_) async => null);
  tearDown(() => imageFileRefusal = was);

  for (final b in Brightness.values) {
    for (final state in _State.values) {
      for (final width in [1700.0, 720.0]) {
        renderTest('${state.name}, ${width.toInt()} (${b.name})', (
          tester,
        ) async {
          final d = await openApp(
            tester,
            _fake(state),
            size: Size(width, 900),
            brightness: b,
          );
          await state.act(tester);
          expectTextInside(tester, width);
          await render(
            tester,
            find.byType(NushiApp),
            'question_${state.name}_${width.toInt()}_${b.name}',
          );
          await closeView(tester, d);
        }, variant: onMac);
      }

      // The phone's page has no files of the computer's: a picture is its
      // words there (localImage), which a test can't ask for.
      if (state == .picture) continue;
      renderTest('the phone, ${state.name} (${b.name})', (tester) async {
        final phone = await startPhone(
          tester,
          _fake(state),
          brightness: b,
          still: true,
        );
        await tester.tap(find.text('The front page'));
        await tester.pumpAndSettle();
        await state.act(tester);
        await render(
          tester,
          find.byType(PhoneApp),
          'question_${state.name}_phone_${b.name}',
        );
        await endPhone(tester, phone);
      });
    }
  }
}

FakeDaemon _fake(_State state) =>
    FakeDaemon([
        chat(
          'c',
          'deshi',
          'The front page',
          folder: '/Users/me/bakery-site',
          status: ChatStatus(
            busy: state.card.status == 'pending',
            waiting: state.card.status == 'pending',
          ),
        ),
      ])
      ..chatItems['c'] = [
        userSays('u', 'Make a new front page for the bakery.'),
        agentSays('m', 'I have the loaves and their prices. One thing first:'),
        asks('t', status: 'in_progress'),
        state.card..questionCall = 't',
        if (state.card.status != 'pending')
          agentSays('m2', 'Good, I start on the page.'),
      ];

/// A picture that is there.
final String _shot = '${Directory.current.parent.path}/docs/images/preview.png';

/// What a card shows, and what is done with it before its picture is taken.
enum _State {
  four,
  code,
  long,
  none,
  picture,
  prose,
  bullets,
  titles,
  instead,
  open,
  answered;

  Item get card => switch (this) {
    four || answered => fourQuestions(
      status: this == answered ? 'answered' : 'pending',
    ),
    code || long || none => previewed(),
    picture => previewed(
      options: [
        option(
          'The shop window',
          about: 'Taken this spring',
          preview: '![The window]($_shot)\n\nWide enough for every screen.',
        ),
        option('The oven', about: 'Darker, and closer'),
      ],
    ),
    prose || bullets => previewed(
      options: [
        option('One page', about: 'Recommended', preview: paragraphs),
        option(
          'Two pages',
          preview:
              '**Order** first:\n\n- Rye, baked\n  every morning\n- Spelt\n\n'
              'Then the opening hours.',
        ),
      ],
    ),
    titles => fourQuestions()..fields.first.title = longTitle,
    open || instead => openQuestion(),
  };

  Future<void> act(WidgetTester tester) async {
    Future<void> tap(Finder on) async {
      await tester.ensureVisible(on.first);
      await tester.pumpAndSettle();
      await tester.tap(on.first);
      await tester.pumpAndSettle();
    }

    switch (this) {
      case four || prose:
        break;
      case bullets:
        await tap(find.text('Two pages'));
      case titles:
        await tester.ensureVisible(find.text(longTitle));
        await tester.pumpAndSettle();
      case instead: // written in the chat's box, beside the question
        await tester.enterText(
          find.descendant(
            of: find.byType(Composer),
            matching: find.byType(TextField),
          ),
          'Wait, the prices changed',
        );
        await tester.pumpAndSettle();
      case code:
        await tap(find.text('A grid'));
      case long:
        await tap(find.text('The whole list'));
      case none:
        await tap(find.text('Nothing yet'));
      case picture:
        // Read and decoded, each off the test's clock.
        for (var i = 0; i < 6; i++) {
          await tester.runAsync(
            () => Future<void>.delayed(const Duration(milliseconds: 200)),
          );
          await tester.pumpAndSettle();
        }
      case open:
        await tester.enterText(
          find.descendant(
            of: find.byType(QuestionCard),
            matching: find.byType(TextField),
          ),
          'The Meadow Bakery',
        );
        await tester.pumpAndSettle();
      case answered:
        await tap(find.text('Please answer the following questions.'));
    }
  }
}

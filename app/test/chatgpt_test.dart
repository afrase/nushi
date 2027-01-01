// A ChatGPT plan in place of a key: the sign-in on Settings › Model providers,
// which waits for the browser, one that is cancelled, fails or has ended, the
// sign-out, and the way to the plan's usage from the menu of models and from a
// turn that failed over its limit.
import 'dart:async';

import 'package:connectrpc/connect.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/composer/composer_plus.dart';
import 'package:nushi/connections/chatgpt.dart';
import 'package:nushi/connections/connections_page.dart';
import 'package:nushi/connections/provider_choices.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/main.dart';

import 'connections_fixture.dart';
import 'fake_daemon.dart';
import 'fake_web_views.dart';
import 'harness.dart';
import 'phone_chat_fixture.dart';
import 'phone_composer_fixture.dart' as composer;
import 'settings_harness.dart';

const _usage = 'https://usage.example/plan';
const _button = 'Continue with ChatGPT';
const _confirmed = "You're using your ChatGPT plan";
const _waiting = 'Continue in your browser.';

Connection _plan({
  String name = 'chatgpt',
  bool signedIn = true,
  bool noPlan = false,
}) => Connection(
  name: name,
  baseUrl: 'https://api.openai.com',
  modelsUrl: 'https://api.openai.com/v1/models',
  models: signedIn ? 9 : 0,
  chatGpt: ChatGPT(
    signedIn: signedIn,
    noPlan: noPlan,
    email: 'rye@bakery.example',
    usagePage: _usage,
  ),
);

final TestConnectionResponse _ended = failing(
  'The ChatGPT sign-in has ended or was taken back: sign in again',
  failure: 'key_refused',
);

/// [FakeConnections] whose sign-ins wait for the test, in [asked].
class _FakePlans extends FakeConnections {
  new([super.all]);

  final waits = <(String, Completer<SignInChatGPTResponse>)>[];
  final signedOut = <String>[];

  @override
  Object? answer(Object input) => switch (input) {
    SignInChatGPTRequest(:final name) =>
      (waits..add((name, Completer()))).last.$2.future,
    SignOutChatGPTRequest(:final name) => () {
      signedOut.add(name);
      all.firstWhere((c) => c.name == name).chatGpt.signedIn = false;
      says[name] = failing(
        'Nobody is signed in to ChatGPT: sign in first',
        failure: 'no_key',
      );
      return SignOutChatGPTResponse();
    }(),
    _ => super.answer(input),
  };

  /// The browser is done, and [c] is there.
  void done(Connection c, {String problem = ''}) {
    all = [
      for (final o in all)
        if (o.name != c.name) o,
      c,
    ];
    says.remove(c.name);
    waits.last.$2.complete(
      SignInChatGPTResponse(connection: c.deepCopy(), problem: problem),
    );
  }
}

/// A turn that failed over the plan's limit, and the option of the model.
final Item _atLimit = Item(
  id: 'n',
  kind: ItemKind.ITEM_KIND_NOTICE,
  status: 'turn_failed',
  text:
      'The turn failed: ChatGPT reported a usage limit for Deshi. '
      'Check your plan and app limits.',
  options: [Option(id: _usage, name: 'Manage usage', kind: 'link')],
);

ConfigOption _model({bool several = true}) => ConfigOption(
  id: 'model',
  category: 'model',
  name: 'Model',
  current: 'chatgpt/baker-1',
  note: 'Using ChatGPT plan',
  notePage: Option(id: _usage, name: 'Manage usage', kind: 'link'),
  values: [
    if (several)
      ConfigValue(value: 'orchard/pippin', name: 'Pippin', group: 'orchard'),
    for (final n in ['Baker', 'Gardener', 'Cellar', 'Miller', 'Cooper'])
      ConfigValue(
        value: 'chatgpt/${n.toLowerCase()}-1',
        name: n,
        group: 'chatgpt',
      ),
  ],
);

FakeDaemon _atTheLimit({String? afterProgress}) {
  final c = chat('c', 'deshi', 'Loaf timers');
  return FakeDaemon([c])
    ..answer = (input) => input is GetChatRequest
        ? GetChatResponse(
            chat: c,
            items: [
              userSays('u', 'Wrap the events'),
              if (afterProgress != null) ...[
                agentSays('a', 'I found the timer.'),
                _atLimit.deepCopy()..text = afterProgress,
              ] else
                _atLimit,
            ],
            config: [_model()],
          )
        : null;
}

void main() {
  setUpAll(loadFonts);

  testWidgets('with none the plan is the first choice: its button waits for '
      'the browser, and the plan is confirmed once', (tester) async {
    final c = _FakePlans();
    final (_, d) = await providersPage(tester, c);
    expect(find.byType(ProviderChoice), findsNWidgets(3));
    expect(
      tester.getTopLeft(find.byType(ChatGptChoice)).dy,
      lessThan(tester.getTopLeft(find.byType(ProviderChoice).first).dy),
    );
    await tapInSight(tester, buttonLabeled(_button));
    expect(c.waits.single.$1, 'chatgpt');
    expect(find.text(_waiting), findsOne);
    expect(buttonLabeled(_button), findsNothing);
    c.done(_plan());
    await tester.pumpAndSettle();
    expect(find.text(_confirmed), findsOne);
    await tapInSight(tester, buttonLabeled('Got it'));
    expect(find.text('ChatGPT plan, rye@bakery.example'), findsOne);
    expect(find.text(', 12 models'), findsOne);
    expect(saying('chatgpt', .connected), findsOne);
    expect(find.byType(ChatGptChoice), findsNothing);
    // Another one has another name.
    await tapInSight(tester, buttonLabeled('Add'));
    await tapInSight(tester, buttonLabeled(_button));
    expect(c.waits.last.$1, 'chatgpt-2');
    d.dispose();
  });

  testWidgets('a cancelled one says nothing, a failed one why, and both can '
      'be tried again', (tester) async {
    final c = _FakePlans(bakeryAndGarden());
    final (fake, d) = await providersPage(tester, c);
    await tapInSight(tester, buttonLabeled('Add'));
    await tapInSight(tester, buttonLabeled(_button));
    await tapInSight(
      tester,
      find.descendant(
        of: find.byType(ChatGptChoice),
        matching: buttonLabeled('Cancel'),
      ),
    );
    expect(fake.cancelled.whereType<SignInChatGPTRequest>(), hasLength(1));
    c.waits.last.$2.completeError(
      ConnectException(Code.canceled, 'context canceled'),
    );
    await tester.pumpAndSettle();
    expect(find.textContaining('canceled'), findsNothing);
    await tapInSight(tester, buttonLabeled(_button));
    const why = 'The sign-in was declined in the browser';
    c.waits.last.$2.completeError(
      ConnectException(Code.failedPrecondition, why),
    );
    await tester.pumpAndSettle();
    expect(find.text(why), findsOne);
    expect(find.text(_confirmed), findsNothing);
    await tapInSight(tester, buttonLabeled(_button));
    expect(find.text(why), findsNothing);
    expect(c.waits, hasLength(3));
    d.dispose();
  });

  testWidgets('one that has ended is signed in to again, under its name', (
    tester,
  ) async {
    final c = _FakePlans([_plan()])..says['chatgpt'] = _ended;
    final (_, d) = await providersPage(tester, c);
    expect(saying('chatgpt', .signInNeeded), findsOne);
    expect(find.text(_ended.problem), findsOne);
    await tapInSight(tester, buttonLabeled(_button));
    expect(c.waits.single.$1, 'chatgpt');
    expect(find.text(_waiting), findsOne);
    c.done(_plan(), problem: 'You are signed in, but only for now.');
    await tester.pumpAndSettle();
    expect(find.text(_confirmed), findsNothing); // it was, long ago
    expect(saying('chatgpt', .connected), findsOne);
    expect(find.text('You are signed in, but only for now.'), findsOne);
    expect(buttonLabeled(_button), findsNothing);
    d.dispose();
  });

  testWidgets('its menu has no form, but its usage and the sign-out', (
    tester,
  ) async {
    final opened = <Uri>[];
    fakeWebViews().open = (url) async => opened.add(url);
    final c = _FakePlans([_plan(), ...bakeryAndGarden()]);
    final (_, d) = await providersPage(tester, c);
    await pickMore(tester, 'chatgpt', 'Manage usage');
    expect(opened, [Uri.parse(_usage)]);
    await tapInSight(
      tester,
      find.byKey(const ValueKey('provider-more-chatgpt')),
    );
    expect(find.byKey(const ValueKey('provider-edit-chatgpt')), findsNothing);
    await tapInSight(tester, find.text('Sign out'));
    expect(c.signedOut, ['chatgpt']);
    expect(saying('chatgpt', .signInNeeded), findsOne);
    expect(buttonLabeled(_button), findsOne);
    await pickMore(tester, 'chatgpt', 'Delete…');
    expect(find.textContaining('You are signed out of ChatGPT too.'), findsOne);
    d.dispose();
  });

  testWidgets('a daemon from before it has no such choice', (tester) async {
    final fake = FakeDaemon([])
      ..answer = _FakePlans().answer
      ..api = chatGptApi - 1;
    final d = await fake.connect(tester);
    await pumpSettings(tester, d, SettingsSection.connections);
    expect(find.byType(ProviderChoice), findsNWidgets(3));
    expect(find.byType(ChatGptChoice), findsNothing);
    d.dispose();
  });

  testWidgets('its usage is a press away at the models and at the limit', (
    tester,
  ) async {
    final opened = <Uri>[];
    fakeWebViews().open = (url) async => opened.add(url);
    final d = await openApp(tester, _atTheLimit());
    expect(find.text(_atLimit.text), findsOne);
    expect(buttonLabeled('Try again'), findsOne);
    await tester.tap(buttonLabeled('Manage usage'));
    await tester.pumpAndSettle();
    expect(opened, [Uri.parse(_usage)]);
    expect(buttonLabeled('Model providers…'), findsNothing);
    await render(tester, find.byType(NushiApp), 'chatgpt_limit');
    await tester.tap(find.byType(MenuField).first);
    await tester.pumpAndSettle();
    expect(find.text('Using ChatGPT plan'), findsOne);
    await render(tester, find.byType(NushiApp), 'chatgpt_models');
    await tester.tap(find.text('orchard').last);
    await tester.pumpAndSettle();
    // Browsing doesn't switch accounts or change the usage link.
    expect(find.text('Using ChatGPT plan'), findsOne);
    expect(opened, hasLength(1));
    await tester.tap(find.text('Manage usage').last);
    await tester.pumpAndSettle();
    expect(opened, hasLength(2));
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a detailed limit notice leaves both actions in reach', (
    tester,
  ) async {
    const notice =
        'The turn failed: ChatGPT reported a usage limit for Deshi. '
        'OpenAI says: The daily limit is reached. '
        'OpenAI suggested waiting 30s before retrying.';
    final d = await openApp(
      tester,
      _atTheLimit(afterProgress: notice),
      size: const Size(720, 900),
    );
    expect(find.text(notice), findsOne);
    expect(buttonLabeled('Manage usage').hitTestable(), findsOne);
    expect(buttonLabeled('Continue').hitTestable(), findsOne);
    expectTextInside(tester, 720);
    await render(tester, find.byType(NushiApp), 'chatgpt_limit_narrow');
    await closeView(tester, d);
  }, variant: onMac);

  for (final several in [false, true]) {
    testWidgets('plan and link fit a small phone at double text size, '
        'multiple providers: $several', (tester) async {
      final (phone, fake) = await openFern(
        tester,
        size: const Size(320, 568),
        scale: 2,
        insets: const EdgeInsets.only(top: 20),
      );
      await composer.says(tester, fake, config: [_model(several: several)]);
      await tester.tap(find.byType(PlusButton));
      await composer.settled(tester);
      final row = find.textContaining(RegExp('^Model '));
      await tester.ensureVisible(row);
      await composer.settled(tester);
      await tester.tap(row);
      await composer.settled(tester);
      expect(find.text('Using ChatGPT plan').hitTestable(), findsOne);
      expect(find.text('Manage usage').hitTestable(), findsOne);
      expectTextInside(tester, 320);
      await endPhone(tester, phone);
    });
  }

  testWidgets('a ChatGPT choice alone does not imply use of the plan', (
    tester,
  ) async {
    final (phone, fake) = await openFern(tester);
    final model = _model()
      ..current = 'orchard/pippin'
      ..clearNote()
      ..clearNotePage();
    await composer.says(tester, fake, config: [model]);
    await tester.tap(find.byType(MenuField).first);
    await composer.settled(tester);
    await tester.tap(find.text('ChatGPT').last);
    await composer.settled(tester);
    expect(find.text('Baker'), findsOne);
    expect(find.text('Using ChatGPT plan'), findsNothing);
    expect(find.text('Manage usage'), findsNothing);
    await endPhone(tester, phone);
  });

  for (final (sizeName, size) in const [
    ('wide', Size(1700, 1000)),
    ('narrow', Size(720, 1000)),
  ]) {
    for (final b in Brightness.values) {
      testWidgets('looks: $sizeName, ${b.name}', (tester) async {
        final c = _FakePlans([
          _plan(),
          _plan(name: 'chatgpt-work', signedIn: false),
          ...bakeryAndGarden(),
        ])..says['chatgpt-work'] = _ended;
        Future<void> look(String state) => render(
          tester,
          find.byType(NushiApp),
          'chatgpt_${state}_${sizeName}_${b.name}',
        );
        final fake = settingsFake();
        fake.answer = c.over(fake.answer);
        final d = await pumpSettingsApp(
          tester,
          fake,
          SettingsSection.connections,
          size: size,
          brightness: b,
        );
        expectTextInside(tester, size.width);
        await checkView(
          tester,
          find.byType(ConnectionsPage),
          'chatgpt_${sizeName}_${b.name}',
        );
        await tapInSight(tester, buttonLabeled('Add'));
        await look('choice');
        await tapInSight(tester, buttonLabeled(_button).first);
        expectTextInside(tester, size.width);
        await look('waiting');
        c.done(_plan(name: 'chatgpt-2'));
        await tester.pumpAndSettle();
        await look('confirm');
        await tapInSight(tester, buttonLabeled('Got it'));
        expect(tester.takeException(), isNull);
        await closeView(tester, d);
      }, variant: onMac);
    }
  }
}

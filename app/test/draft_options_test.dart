import 'package:connectrpc/connect.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';

import 'fake_daemon.dart';
import 'harness.dart';

// What a chat that hasn't started could run on (Daemon.draftOptions): the
// daemon's answer as it came, and no call from the phone or to a daemon that
// lacks it.

Iterable<GetDraftOptionsRequest> _asked(FakeDaemon fake) =>
    fake.calls.whereType<GetDraftOptionsRequest>();

// Out of alphabetical order, with a provider that has no model, a pick that
// is gone and each word on effort, so that a sorted, trimmed or filled in
// answer differs from it.
GetDraftOptionsResponse _bakery() => GetDraftOptionsResponse(
  state: DraftOptionsState.DRAFT_OPTIONS_STATE_KNOWN,
  providers: ['windmill', 'cellar', 'bakery'],
  models: [
    DraftModel(
      value: 'windmill/stone/rye',
      provider: 'windmill',
      id: 'stone/rye',
      name: 'Rye',
      description: 'Slow and dark',
      group: 'Loaves',
      effortConfidence: DraftEffortConfidence.DRAFT_EFFORT_CONFIDENCE_CONFIRMED,
      effort: ConfigOption(
        id: 'kneading',
        name: 'Kneading',
        category: 'thought_level',
        type: 'select',
        current: 'long',
        values: [
          ConfigValue(value: 'short', name: 'Short'),
          ConfigValue(value: 'long', name: 'Long', description: 'By hand'),
          ConfigValue(value: 'brief', name: 'Brief'),
        ],
      ),
    ),
    DraftModel(
      value: 'windmill/barley',
      provider: 'windmill',
      id: 'barley',
      name: 'Barley',
      effortConfidence:
          DraftEffortConfidence.DRAFT_EFFORT_CONFIDENCE_UNCONFIRMED,
      effort: ConfigOption(
        id: 'kneading',
        values: [ConfigValue(value: 'short', name: 'Short')],
      ),
    ),
    DraftModel(
      value: 'bakery/bun',
      provider: 'bakery',
      id: 'bun',
      name: 'Bun',
      effortConfidence: DraftEffortConfidence.DRAFT_EFFORT_CONFIDENCE_NONE,
    ),
    DraftModel(
      value: 'apple cake',
      name: 'apple cake',
      isDefault: true,
      effortConfidence: DraftEffortConfidence.DRAFT_EFFORT_CONFIDENCE_UNKNOWN,
    ),
  ],
  partial: true,
  model: DraftPick(
    value: 'windmill/stone/rye',
    source: DraftPickSource.DRAFT_PICK_SOURCE_REQUESTED,
  ),
  effort: DraftPick(
    value: 'long',
    source: DraftPickSource.DRAFT_PICK_SOURCE_DEFAULT,
    missing: 'overnight',
  ),
);

GetDraftOptionsResponse _nothing(DraftOptionsState state) =>
    GetDraftOptionsResponse(
      state: state,
      model: DraftPick(source: DraftPickSource.DRAFT_PICK_SOURCE_NONE),
      effort: DraftPick(source: DraftPickSource.DRAFT_PICK_SOURCE_NONE),
    );

void main() {
  testWidgets('asks with the agent, folder and model', (tester) async {
    final fake = FakeDaemon([])
      ..on((r) => r is GetDraftOptionsRequest ? _bakery() : null);
    final d = await fake.connect(tester);
    expect(_asked(fake), isEmpty);
    await d.draftOptions('baker', '/work/bread', model: 'windmill/stone/rye');
    await d.draftOptions('baker', '');
    expect(_asked(fake), [
      GetDraftOptionsRequest(
        agent: 'baker',
        folder: '/work/bread',
        model: 'windmill/stone/rye',
      ),
      GetDraftOptionsRequest(agent: 'baker', folder: '', model: ''),
    ]);
    await closeView(tester, d);
  });

  testWidgets('gives the whole answer, whatever its state', (tester) async {
    for (final answer in [
      _bakery,
      () => _nothing(DraftOptionsState.DRAFT_OPTIONS_STATE_NEEDS_SETUP),
      () => _nothing(DraftOptionsState.DRAFT_OPTIONS_STATE_UNSUPPORTED),
    ]) {
      final fake = FakeDaemon([])
        ..api = draftOptionsApi
        ..on((r) => r is GetDraftOptionsRequest ? answer() : null);
      final d = await fake.connect(tester);
      expect(await d.draftOptions('baker', '/work/bread'), answer());
      await closeView(tester, d);
    }
  });

  testWidgets('a failure is thrown, not taken for a call left out', (
    tester,
  ) async {
    final fake = FakeDaemon([])
      ..on(
        (r) => r is GetDraftOptionsRequest
            ? throw ConnectException(Code.internal, 'the oven is out')
            : null,
      );
    final d = await fake.connect(tester);
    await expectLater(
      d.draftOptions('baker', '/work/bread'),
      throwsA(
        isA<ConnectException>()
            .having((e) => e.code, 'code', Code.internal)
            .having((e) => e.message, 'message', 'the oven is out'),
      ),
    );
    await closeView(tester, d);
  });

  testWidgets('an older daemon and the phone are never asked', (tester) async {
    final older = FakeDaemon([])..api = draftOptionsApi - 1;
    final d = await older.connect(tester);
    expect(d.daemonApi, draftOptionsApi - 1);
    expect(await d.draftOptions('baker', '/work/bread'), isNull);
    expect(_asked(older), isEmpty);
    await closeView(tester, d);

    final fake = FakeDaemon([]);
    final phone = Daemon(transport: fake, remote: true);
    addTearDown(phone.dispose);
    await phone.ping();
    expect(phone.daemonApi, apiVersion);
    expect(await phone.draftOptions('baker', '/work/bread'), isNull);
    expect(_asked(fake), isEmpty);
  });
}

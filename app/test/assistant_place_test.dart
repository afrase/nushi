import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/settings/settings.dart';
import 'package:nushi/window/visits.dart';
import 'package:nushi/window/where_you_were.dart';

import 'assistant_fixture.dart';
import 'fake_daemon.dart';
import 'harness.dart';

// The assistant's place (ADR 0168): one place per page, kept across a
// relaunch as `#assistant/<page>`, and the place its chat shows in.

const _today = AssistantPlace(AssistantPage.today);
const _schedules = AssistantPlace(AssistantPage.schedules);

void main() {
  test('equal on the same page only', () {
    expect(_today, const AssistantPlace(AssistantPage.today));
    expect(_today.hashCode, const AssistantPlace(AssistantPage.today).hashCode);
    expect(_today, isNot(_schedules));
    expect(_today, isNot(const ChatPlace()));
    expect(const Visit(_today), isNot(const Visit(_schedules)));
    expect({
      _today,
      _schedules,
      AssistantPlace(AssistantPage.values.first),
    }, hasLength(2));
  });

  test('kept as #assistant/<page>, and read back', () {
    const where = Where(
      chat: 'c',
      view: _schedules,
      visits: [
        Visit(ChatPlace(), chat: 'c'),
        Visit(_today),
        Visit(_schedules),
      ],
      at: 2,
    );
    expect(where.json['view'], 'assistant/schedules');
    expect(where.json['visits'], [
      'c',
      '#assistant/today',
      '#assistant/schedules',
    ]);
    expect(Where.read(where.json), where);
    // A page this app doesn't know comes back as no place.
    expect(Where.read({'view': 'assistant/memory'})!.view, const ChatPlace());
    expect(
      Where.read({
        'visits': ['#assistant/memory', 'c'],
      })!.visits,
      [const Visit(ChatPlace(), chat: 'c')],
    );
  });

  testWidgets('Back and Forward go between its pages', (tester) async {
    final fake = withAssistant(
      FakeDaemon([chat('c', 'claude', 'Prune the roses')]),
    );
    final d = await fake.connect(tester);
    d
      ..select('c')
      ..go(_today)
      ..go(_schedules);
    expect(d.place, _schedules);
    d.goBack();
    expect(d.place, _today);
    d.goBack();
    expect(d.place, const ChatPlace());
    expect(d.selectedId, 'c');
    d.goForward();
    expect(d.place, _today);
    await closeView(tester, d);
  });

  testWidgets('a relaunch on its place while it is off comes back on the '
      'chat behind it', (tester) async {
    whereYouWere.value = const Where(chat: 'c', view: _today);
    final fake = FakeDaemon([chat('c', 'claude', 'Prune the roses')]);
    final d = await fake.connect(tester);
    expect(d.place, const ChatPlace());
    expect(d.selectedId, 'c');
    await closeView(tester, d);
  });
}

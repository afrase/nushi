import 'package:fixnum/fixnum.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/agents/agents.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';

import 'fake_daemon.dart';
import 'harness.dart';
import 'settings_harness.dart';

InspectSessionResponse _report(InspectSessionRequest q) {
  if (q.section != 0) {
    expect(q.at, Int64(24));
    expect(q.section, 1);
    return InspectSessionResponse(
      text: q.offset == 0 ? 'Measure the flour.' : 'Knead the dough.',
      nextOffset: q.offset == 0 ? Int64(18) : Int64.ZERO,
    );
  }
  final spend = SessionSpend(
    input: Int64(1300),
    cacheRead: Int64(8000),
    cacheWrite: Int64(700),
    output: Int64(620),
    reasoning: Int64(220),
    estimated: 0.021,
    estimatedRequests: Int64(1),
    requests: Int64(1),
    modelMs: Int64(6500),
  );
  final total = spend.deepCopy()
    ..requests = Int64(2)
    ..missing = Int64(1)
    ..unpriced = Int64(1)
    ..shellMs = Int64(810)
    ..mcpMs = Int64(203);
  final before = q.at == 19;
  return InspectSessionResponse(
    at: q.at == 0 ? Int64(24) : q.at,
    window: Int64(128000),
    tokens: Int64(before ? 110200 : 11400),
    compactAt: Int64(108800),
    compactions: [
      ContextChange(
        record: Int64(20),
        before: Int64(110200),
        after: Int64(11400),
      ),
    ],
    sections: [
      ContextSection(
        kind: 'Tool results',
        record: Int64(23),
        source: 'c3',
        tokens: Int64(before ? 104400 : 5600),
        hasContent: true,
      ),
      for (final (kind, count) in [
        ('Project instructions', 2200),
        ('Summary', 1800),
        ('MCP descriptions', 900),
        ('Loaded skills', 600),
        ('System prompt', 300),
      ])
        ContextSection(kind: kind, tokens: Int64(count), record: Int64(1)),
    ],
    total: total,
    providers: [MapEntry('Bakery', total)],
    turns: [
      TurnSpend(
        turn: Int64(2),
        connection: 'Bakery',
        model: 'rye-large',
        total: total,
        how: 'done',
        elapsedMs: Int64(8510),
        attempts: [
          RequestSpend(
            request: Int64(16),
            status: 'void',
            total: SessionSpend(
              requests: Int64(1),
              missing: Int64(1),
              unpriced: Int64(1),
            ),
          ),
          RequestSpend(
            request: Int64(18),
            status: 'compact',
            purpose: 'compact',
            retry: true,
            priceSource: 'catalog',
            total: spend,
            bytes: Int64(6320),
          ),
        ],
      ),
    ],
  );
}

void main() {
  setUpAll(loadFonts);

  testWidgets('Deshi spending reads saved sessions only on demand', (
    tester,
  ) async {
    viewport(tester, const Size(1000, 760));
    final sum = _report(InspectSessionRequest()).total;
    final fake = settingsFake()
      ..usage = GetUsageResponse()
      ..on(
        (q) => q is GetDeshiSpendingRequest
            ? GetDeshiSpendingResponse(
                total: sum,
                providers: [MapEntry('Bakery', sum)],
                folders: [MapEntry('/bread', sum)],
              )
            : null,
      );
    fake.agents.add(Agent(name: 'deshi', title: 'Deshi', builtIn: true));
    final d = await fake.connect(tester);
    await listAgents(d.client);
    await pumpSettings(tester, d, SettingsSection.usage);
    final calls = fake.calls.whereType<GetDeshiSpendingRequest>();
    expect(calls, isEmpty);
    await render(tester, find.byType(MaterialApp), 'deshi-usage');
    await tester.tap(find.text('View spending'));
    await tester.pumpAndSettle();
    expect(calls.length, 1);
    expect(find.text('Bakery'), findsOneWidget);
    expect(find.text('/bread'), findsOneWidget);
    await render(tester, find.byType(MaterialApp), 'deshi-totals');
    await tester.tap(find.text('Done'));
    await tester.pumpAndSettle();
    await closeView(tester, d);
  });
}

import 'package:fixnum/fixnum.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/agents/agents.dart';
import 'package:nushi/chats/chat.dart';
import 'package:nushi/chats/details_panel.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/settings/settings.dart';
import 'package:nushi/theme/theme.dart';

import 'fake_daemon.dart';
import 'harness.dart';
import 'settings_harness.dart';

const _proofFile = '/bread/.agents/skills/proof/SKILL.md';

ActivityReport _activity() => ActivityReport(
  skillTokens: Int64(340),
  mcpTokens: Int64(900),
  skills: [
    SkillActivity(
      name: 'proof',
      file: _proofFile,
      loads: Int64(1),
      tokens: Int64(600),
    ),
  ],
  tools: [
    ToolActivity(
      kind: 'bash',
      calls: Int64(5),
      resultTokens: Int64(2400),
      waitMs: Int64(810),
    ),
    ToolActivity(
      kind: 'list',
      server: 'pantry',
      calls: Int64(1),
      resultTokens: Int64(290),
      waitMs: Int64(5),
    ),
    ToolActivity(
      kind: 'call',
      server: 'pantry',
      tool: 'weigh',
      calls: Int64(3),
      resultTokens: Int64(3900),
      waitMs: Int64(198),
      repeated: Int64(1),
      failed: Int64(1),
      truncated: Int64(1),
      starts: Int64(1),
      startupMs: Int64(67),
      bytes: Int64(18200),
    ),
  ],
);

InspectSessionResponse _report(InspectSessionRequest q) {
  if (q.capabilities) {
    expect(q.at, Int64(24));
    return InspectSessionResponse(
      at: q.at,
      capabilities: SessionCapabilities(
        nativeTools: ['bash', 'mcp'],
        skills: [
          SkillCapability(
            name: 'proof',
            description: 'Check the dough before baking.',
            file: _proofFile,
            scope: 'project',
            state: 'available',
            display: 'whole',
          ),
          SkillCapability(
            name: 'glaze',
            description: 'Finish a loaf.',
            file: '/bread/.agents/skills/glaze/SKILL.md',
            scope: 'project',
            state: 'manual',
            display: 'unlisted',
          ),
          SkillCapability(
            name: 'proof',
            file: '/home/baker/.agents/skills/proof/SKILL.md',
            scope: 'user',
            state: 'shadowed',
            display: 'unlisted',
            hiddenBy: _proofFile,
          ),
        ],
        servers: [
          ServerCapability(
            name: 'pantry',
            transport: 'http',
            scope: 'user',
            state: 'connected',
            auth: 'saved sign-in',
            display: 'signatures',
            tools: [
              CapabilityTool(
                name: 'weigh',
                description: 'Measure ingredients in grams.',
                inputSchema: '{"type":"object"}',
              ),
            ],
          ),
          ServerCapability(
            name: 'recipes',
            transport: 'stdio',
            scope: 'project',
            state: 'not allowed',
            display: 'unlisted',
          ),
        ],
      ),
    );
  }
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
    activity: _activity(),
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
        ('Project instructions', 1860),
        ('Skill descriptions', 340),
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
                activity: _activity(),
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
    await tester.tap(find.text('Skill and tool activity'));
    await tester.pumpAndSettle();
    expect(find.text('MCP lookups'), findsOneWidget);
    expect(find.text('1 explicit load'), findsOneWidget);
    await tester.tap(find.text('Done'));
    await tester.pumpAndSettle();
    await closeView(tester, d);
  });
  for (final width in [1700, 720]) {
    testWidgets('Inspect retained text and spending at $width', (tester) async {
      viewport(tester, Size(width.toDouble(), 860));
      collapsedWidgets.value = {};
      final fake = FakeDaemon([chat('c', 'deshi', 'Bread')])
        ..on((q) => q is InspectSessionRequest ? _report(q) : null);
      final d = await fake.connect(tester);
      addTearDown(d.dispose);
      final state = ChatState('c', '/bread')
        ..agent = 'deshi'
        ..usage = Usage(cost: 0.8, currency: 'USD', estimatedUsd: 0.24);
      await tester.pumpWidget(
        themed(
          Align(
            alignment: Alignment.centerRight,
            child: SizedBox(
              width: DetailsPanel.width,
              child: DetailsPanel(chat: state, daemon: d, onChanges: () {}),
            ),
          ),
          tokens: width == 720 ? Tokens.light : Tokens.dark,
          banner: false,
        ),
      );
      await tester.pumpAndSettle();
      final requests = fake.calls.whereType<InspectSessionRequest>();
      expect(requests, isEmpty);
      expect(find.text('Estimated cost'), findsOneWidget);
      Future<void> open(String name) async {
        final target = find.text(name).last;
        await tester.ensureVisible(target);
        await tester.pumpAndSettle();
        await tester.tap(target);
        await tester.pumpAndSettle();
      }

      await open('Inspect usage and context');
      expect(requests.single.chatId, 'c');
      expect(find.text('80%'), findsOneWidget);
      expect(find.text('220'), findsOneWidget);
      expect(find.text(r'$0.0210'), findsOneWidget);
      await render(tester, find.byType(MaterialApp), 'spending-$width');
      await open('Turn 2');
      await open('Request 18, retry, compaction');
      expect(find.text('Estimated from catalog rates'), findsOneWidget);
      await open('Context');
      expect(find.text('11,400 of 128,000 tokens'), findsOneWidget);
      await open('Tool results');
      expect(requests.length, 1);
      await render(tester, find.byType(MaterialApp), 'context-$width');
      await open('View text');
      expect(find.text('Measure the flour.'), findsOneWidget);
      await open('Load more');
      expect(find.text('Knead the dough.'), findsOneWidget);
      await open('Done');
      await open('Compactions');
      await open('Before');
      expect(find.text('110,200 of 128,000 tokens'), findsOneWidget);
      await open('Current context');
      await open('Refresh');
      expect(requests.last.at, Int64.ZERO);
      final inventory = requests.where((q) => q.capabilities);
      expect(inventory, isEmpty);
      await open('Capabilities');
      expect(inventory.length, 1);
      expect(find.text('Full description'), findsOneWidget);
      expect(find.text('Project, 1 explicit load'), findsOneWidget);
      expect(find.text('Shadowed'), findsOneWidget);
      expect(find.text('Needs trust'), findsOneWidget);
      await render(tester, find.byType(MaterialApp), 'capabilities-$width');
      await open('proof');
      expect(find.text(_proofFile), findsOneWidget);
      await open('proof');
      await open('pantry');
      expect(find.textContaining('Sign-in saved'), findsOneWidget);
      await open('weigh');
      expect(find.text('{"type":"object"}'), findsOneWidget);
      await open('Activity');
      expect(find.text('1 explicit load'), findsOneWidget);
      expect(find.text('600 tokens'), findsOneWidget);
      expect(
        find.textContaining('3 calls, 1 lookup, 4,190 tokens'),
        findsOneWidget,
      );
      await render(tester, find.byType(MaterialApp), 'activity-$width');
      await open('weigh');
      expect(find.text('67ms'), findsOneWidget);
      expect(find.text('18,200'), findsOneWidget);
      await tester.ensureVisible(find.text('18,200'));
      await tester.pumpAndSettle();
      await render(tester, find.byType(MaterialApp), 'tool-activity-$width');
      await open('Capabilities');
      expect(inventory.length, 1);
      await open('Refresh');
      expect(inventory.length, 2);
      await open('Done');
      expect(tester.takeException(), isNull);
      await tester.pumpWidget(const SizedBox());
    });
  }
  testWidgets('Older daemons have no session inspector', (tester) async {
    final fake = FakeDaemon([])..api = inspectionApi - 1;
    final d = await fake.connect(tester);
    final state = ChatState('c', '/bread')..agent = 'deshi';
    await tester.pumpWidget(
      themed(DetailsPanel(chat: state, daemon: d, onChanges: () {})),
    );
    await tester.pumpAndSettle();
    expect(find.text('Inspect usage and context'), findsNothing);
    await closeView(tester, d);
  });
}

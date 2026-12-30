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
      kind: 'view_image',
      calls: Int64(2),
      resultTokens: Int64(6000),
    ),
    ToolActivity(
      kind: 'list',
      server: 'pantry',
      calls: Int64(1),
      resultTokens: Int64(290),
      waitMs: Int64(5),
    ),
    ToolActivity(
      kind: 'explain',
      server: 'pantry',
      tool: 'weigh',
      calls: Int64.ONE,
      resultTokens: Int64(125),
      waitMs: Int64(4),
    ),
    ToolActivity(
      kind: 'call',
      server: 'pantry',
      tool: 'weigh',
      calls: Int64(2),
      resultTokens: Int64(3900),
      waitMs: Int64(198),
      repeated: Int64(1),
      failed: Int64(1),
      truncated: Int64(1),
      starts: Int64(1),
      startupMs: Int64(67),
      bytes: Int64(18200),
    ),
    ToolActivity(
      kind: 'call',
      server: 'pantry',
      tool: 'check_stock',
      calls: Int64.ONE,
      resultTokens: Int64(1600),
      waitMs: Int64(2100),
    ),
  ],
);

InspectSessionResponse _report(InspectSessionRequest q) {
  if (q.capabilities) {
    expect(q.at, Int64(24));
    return InspectSessionResponse(
      at: q.at,
      capabilities: SessionCapabilities(
        nativeTools: ['bash', 'mcp', 'view_image'],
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
    ..requests = Int64(6)
    ..estimated = 3.704
    ..estimatedRequests = Int64(5)
    ..missing = Int64(1)
    ..unpriced = Int64(1)
    ..shellMs = Int64(810)
    ..mcpMs = Int64(2307);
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
        title: 'cat recipes/rye.md',
        tokens: Int64(before ? 104400 : 5600),
        hasContent: true,
      ),
      for (final (kind, count) in [
        ('User messages', 500),
        ('Project instructions', 1360),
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
      for (final (i, (title, cause, usd)) in const [
        ('Bake a rye loaf for Saturday', '', 0.4),
        ('How much flour is left in the pantry?', '', 1.2),
        ('', 'compact', 0.0),
        ('', 'command ended', 0.004),
        ('Write the week plan for the bakery, with a list', '', 2.1),
      ].indexed)
        TurnSpend(
          turn: Int64(i + 1),
          title: title,
          cause: cause,
          connection: 'Bakery',
          model: 'rye-large',
          startedMs: Int64(
            DateTime(2026, 11, 3, 9, 10 * i).millisecondsSinceEpoch,
          ),
          how: i == 1 ? 'stopped' : 'done',
          rewound: i == 1,
          elapsedMs: Int64(8510),
          total: usd == 0
              ? SessionSpend(
                  requests: Int64(1),
                  missing: Int64(1),
                  unpriced: Int64(1),
                )
              : (spend.deepCopy()
                  ..estimated = usd
                  ..estimatedRequests = Int64(i == 4 ? 2 : 1)
                  ..requests = Int64(i == 4 ? 2 : 1)),
          attempts: [
            RequestSpend(
              request: Int64(18),
              retry: i == 4,
              priceSource: usd == 0 ? '' : 'catalog',
              total: spend,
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
    final estimated = _report(InspectSessionRequest()).total;
    final reported = SessionSpend(requests: Int64.ONE, reported: 1);
    final free = SessionSpend(
      requests: Int64.ONE,
      estimatedRequests: Int64.ONE,
    );
    final sum = estimated.deepCopy()
      ..requests += reported.requests + free.requests
      ..estimatedRequests += free.estimatedRequests
      ..reported = reported.reported;
    final fake = settingsFake()
      ..usage = GetUsageResponse()
      ..on(
        (q) => q is GetDeshiSpendingRequest
            ? GetDeshiSpendingResponse(
                activity: _activity(),
                total: sum,
                providers: [
                  MapEntry('Bakery', estimated),
                  MapEntry('Mill', reported),
                  MapEntry('Pantry', free),
                ],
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
    await tester.tap(find.text('View costs'));
    await tester.pumpAndSettle();
    expect(calls.length, 1);
    expect(find.text(r'≈$4.70'), findsNWidgets(2));
    expect(
      find.textContaining(r'Reported cost: $1.00. Estimated API cost: $3.70'),
      findsOneWidget,
    );
    expect(find.text(r'≈$3.70'), findsOneWidget);
    expect(find.text(r'$1.00'), findsOneWidget);
    expect(find.text(r'≈$0.00'), findsOneWidget);
    expect(find.text('Bakery'), findsOneWidget);
    expect(find.text('/bread'), findsOneWidget);
    expect(find.text('Bash'), findsOneWidget);
    await render(tester, find.byType(MaterialApp), 'deshi-totals');
    await tester.tap(find.byTooltip('Close'));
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
        ..loaded = true
        ..agent = 'deshi'
        ..title = 'Rye for the weekend'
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
      expect(find.text('Reported cost'), findsOneWidget);
      expect(find.text(r'$0.80'), findsOneWidget);
      expect(find.text('Estimated API cost'), findsOneWidget);
      expect(find.text(r'$0.24'), findsOneWidget);
      await render(
        tester,
        find.byType(MaterialApp),
        'deshi-costs-$width',
        crop: tester.getRect(find.byType(DetailsPanel)),
      );
      Future<void> open(String name) async {
        final target = find.text(name).last;
        await tester.ensureVisible(target);
        await tester.pumpAndSettle();
        await tester.tap(target);
        await tester.pumpAndSettle();
      }

      await open('Usage of this chat');
      expect(requests.single.chatId, 'c');
      expect(find.text('Rye for the weekend'), findsOneWidget);
      expect(find.text(r'≈$3.70'), findsOneWidget);
      expect(find.text(r'≈$2.10'), findsOneWidget);
      expect(find.text(r'≈<$0.01'), findsOneWidget);
      expect(
        find.textContaining('Estimated API cost from public prices'),
        findsOneWidget,
      );
      expect(find.textContaining('1 request reported no'), findsOneWidget);
      expect(find.text('Compacted the chat'), findsOneWidget);
      expect(find.text('Went on by itself'), findsOneWidget);
      expect(find.text('Unknown'), findsOneWidget);
      double top(String text) => tester.getTopLeft(find.text(text)).dy;
      const plan = 'Write the week plan for the bakery, with a list';
      const flour = 'How much flour is left in the pantry?';
      expect(top('Went on by itself'), lessThan(top(flour)));
      await render(tester, find.byType(MaterialApp), 'cost-$width');
      await open('Most expensive');
      expect(top(flour), lessThan(top('Went on by itself')));
      await open(plan);
      expect(find.text('2, 1 tried again'), findsOneWidget);
      expect(find.text('Bakery/rye-large'), findsOneWidget);
      await render(tester, find.byType(MaterialApp), 'cost-open-$width');
      await open(flour);
      expect(
        find.textContaining('still counts after a rewind'),
        findsOneWidget,
      );

      await open('Context');
      expect(find.text('9% full'), findsOneWidget);
      expect(find.textContaining('compacts the chat at'), findsOneWidget);
      await render(tester, find.byType(MaterialApp), 'context-$width');
      await open('Results of commands and tools');
      expect(find.text('cat recipes/rye.md'), findsOneWidget);
      expect(find.text('c3'), findsNothing);
      expect(requests.length, 1);
      await render(tester, find.byType(MaterialApp), 'context-open-$width');
      await open('View');
      expect(find.text('Measure the flour.'), findsOneWidget);
      await open('Load more');
      expect(find.text('Knead the dough.'), findsOneWidget);
      await open('Done');
      await open('Show before');
      expect(find.text('86% full'), findsOneWidget);
      expect(find.text('Before the compaction'), findsOneWidget);
      await render(tester, find.byType(MaterialApp), 'context-before-$width');
      await open('Back to now');
      expect(find.text('9% full'), findsOneWidget);
      await open('Refresh');
      expect(requests.last.at, Int64.ZERO);

      final inventory = requests.where((q) => q.capabilities);
      expect(inventory, isEmpty);
      await open('Tools');
      expect(inventory.length, 1);
      expect(find.text('10 uses'), findsOneWidget);
      expect(find.text('Image reads'), findsOneWidget);
      expect(find.textContaining('2 image reads'), findsOneWidget);
      expect(find.textContaining('1 failed'), findsOneWidget);
      expect(find.text('Needs trust'), findsOneWidget);
      await render(tester, find.byType(MaterialApp), 'tools-$width');
      // The same server appears again under Ready to use.
      final used = find.text('pantry').first;
      await tester.tap(used);
      await tester.pumpAndSettle();
      expect(find.text('3 calls'), findsOneWidget);
      expect(top('weigh'), top('3.9k'));
      expect(top('weigh'), top('198 ms'));
      expect(top('Listed tools'), top('290'));
      expect(top('Read about weigh'), top('125'));
      expect(top('Tool calls'), lessThan(top('weigh')));
      expect(top('check_stock'), lessThan(top('Lookups')));
      expect(top('Lookups'), lessThan(top('Listed tools')));
      expect(find.text('1 failed'), findsOneWidget);
      expect(find.text('1 repeated input'), findsOneWidget);
      expect(find.text('1 result cut short'), findsOneWidget);
      final server = find.byKey(
        const ValueKey<Object>(('used server', 'pantry')),
      );
      final rules = find.descendant(of: server, matching: find.byType(Divider));
      final leader = tester.getRect(rules.first);
      expect(leader.left, greaterThanOrEqualTo(tester.getTopRight(used).dx));
      expect(
        leader.right,
        lessThan(tester.getTopLeft(find.text('3 calls')).dx),
      );
      final rule = tester.getRect(rules.at(1));
      expect(rule.left, tester.getTopLeft(find.text('weigh')).dx);
      expect(rule.right, tester.getTopRight(find.text('3.9k')).dx);
      expect(rule.top, greaterThan(top('weigh')));
      expect(rule.bottom, lessThanOrEqualTo(top('check_stock')));
      Future<void> renderServer(int size) => render(
        tester,
        find.byType(MaterialApp),
        'tools-used-$size',
        crop: tester.getRect(server),
      );
      await renderServer(width);
      if (width == 720) {
        tester.view.physicalSize = const Size(520, 860);
        await tester.pumpAndSettle();
        expect(
          find.text('2 times, waited 198 ms, 3.9k result tokens'),
          findsOneWidget,
        );
        expect(
          find.text('1 time, waited 2s, 1.6k result tokens'),
          findsOneWidget,
        );
        await renderServer(520);
        tester.view.physicalSize = const Size(720, 860);
        await tester.pumpAndSettle();
      }
      await tester.tap(used);
      await tester.pumpAndSettle();
      await open('pantry');
      await open('View');
      expect(find.textContaining('{"type":"object"}'), findsOneWidget);
      await open('Done');
      await open('3 skills');
      expect(find.text('Replaced by another'), findsOneWidget);
      await render(tester, find.byType(MaterialApp), 'tools-open-$width');
      await open('Cost');
      await open('Tools');
      expect(inventory.length, 1);
      await open('Refresh');
      expect(inventory.length, 2);
      await tester.tap(find.byTooltip('Close'));
      await tester.pumpAndSettle();
      expect(find.text('10 uses'), findsNothing);
      expect(tester.takeException(), isNull);
      await tester.pumpWidget(const SizedBox());
    });
  }
  testWidgets('Rows stay open, and odd reports are told as they are', (
    tester,
  ) async {
    viewport(tester, const Size(520, 700));
    collapsedWidgets.value = {};
    var report = _report(InspectSessionRequest());
    report.turns.last.title = '';
    report.activity.tools.removeWhere(
      (t) => t.kind != 'call' || t.tool != 'weigh',
    );
    report.activity.tools.single.kind = 'rejected';
    final fake = FakeDaemon([chat('c', 'deshi', 'Bread')])
      ..on(
        (q) => q is InspectSessionRequest
            ? q.capabilities || q.at != 0
                  ? _report(q)
                  : report
            : null,
      );
    final d = await fake.connect(tester);
    final state = ChatState('c', '/bread')..agent = 'deshi';
    await tester.pumpWidget(
      themed(
        MediaQuery(
          data: const MediaQueryData(
            size: Size(520, 700),
            textScaler: TextScaler.linear(1.5),
          ),
          child: DetailsPanel(chat: state, daemon: d, onChanges: () {}),
        ),
      ),
    );
    await tester.pumpAndSettle();
    Future<void> open(String name) async {
      await tester.ensureVisible(find.text(name).last);
      await tester.pumpAndSettle();
      await tester.tap(find.text(name).last);
      await tester.pumpAndSettle();
    }

    await open('Usage of this chat');
    expect(find.text('Turn 5'), findsOneWidget); // as an older daemon has it
    await open('Bake a rye loaf for Saturday');
    expect(find.text('New to the model'), findsOneWidget);
    await open('Most expensive');
    expect(find.text('New to the model'), findsOneWidget);
    await open('Context');
    await open('Show before');
    await open('Back to now');
    await open('Tools');
    expect(find.text('Tried, not used'), findsOneWidget);
    await tester.tap(find.text('pantry').first);
    await tester.pumpAndSettle();
    expect(find.text('Refused attempts'), findsOneWidget);
    expect(find.text('Tool calls'), findsNothing);
    expect(find.text('weigh'), findsOneWidget);
    await open('Cost');
    double top(String text) => tester.getTopLeft(find.text(text)).dy;
    expect(
      top('How much flour is left in the pantry?'),
      lessThan(top('Bake a rye loaf for Saturday')),
    );
    expect(find.text('New to the model'), findsOneWidget);

    // A fork has the messages and none of their costs.
    report = InspectSessionResponse(at: Int64(30), total: SessionSpend());
    await open('Refresh');
    expect(find.text('Nothing yet'), findsOneWidget);
    expect(find.text('Cost unknown'), findsNothing);
    expect(tester.takeException(), isNull);
    await tester.tap(find.byTooltip('Close'));
    await tester.pumpAndSettle();
    await closeView(tester, d);
  });

  testWidgets('Older daemons have no session inspector', (tester) async {
    final fake = FakeDaemon([])..api = inspectionApi - 1;
    final d = await fake.connect(tester);
    final state = ChatState('c', '/bread')..agent = 'deshi';
    await tester.pumpWidget(
      themed(DetailsPanel(chat: state, daemon: d, onChanges: () {})),
    );
    await tester.pumpAndSettle();
    expect(find.text('Usage of this chat'), findsNothing);
    await closeView(tester, d);
  });
}

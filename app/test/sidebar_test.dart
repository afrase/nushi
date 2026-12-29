import 'package:fixnum/fixnum.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/agents/agent_mark.dart';
import 'package:nushi/composer/model_names.dart';
import 'package:nushi/controls/controls.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/main.dart';
import 'package:nushi/settings/settings.dart';
import 'package:nushi/sidebar/arrangement.dart';
import 'package:nushi/sidebar/sidebar.dart';
import 'package:nushi/sidebar/sidebar_row.dart';
import 'package:nushi/text/clock.dart';
import 'package:nushi/theme/theme.dart';
import 'package:nushi/theme/tokyo_night.dart';

import 'fake_daemon.dart';
import 'harness.dart';
import 'sidebar_fixture.dart';

/// Chats of all five agents, in each status.
final List<Chat> sidebarChats = [
  chat('a', 'claude', 'Fix the login redirect', status: ChatStatus(busy: true))
    ..jiraKey = 'ACME-12',
  chat(
    'b',
    'codex',
    'Bump the API version',
    age: 1,
    status: ChatStatus(busy: true, waiting: true),
  ),
  chat('c', 'ante', 'Profile the transcript', age: 2),
  chat(
    'd',
    'omp',
    'Try the new parser',
    age: 3,
    status: ChatStatus(asleep: true),
  ),
  chat('e', 'claude', 'Scratch questions', folder: '/tmp/s', age: 4),
  chat('f', 'codex', 'Release notes', folder: '/Users/me/site', age: 5),
  chat('g', 'ante', 'Logs', folder: '/Users/me/site', age: 6),
  chat('h', 'omp', 'Fonts', folder: '/Users/me/site', age: 7),
  chat('j', 'pig', 'Port the tests', folder: '/Users/me/site', age: 7),
  chat(
    'i',
    'mystery',
    'An agent Nushi has no mark for',
    folder: '/Users/me/site',
    age: 8,
  ),
];

/// In one project, with and without a worktree and a known provider.
List<Chat> _modelChats() {
  const repo = '/tmp/delta';
  Chat row(String id, String title, String branch, String group, String name) {
    final folder = '$repo/.trees/$branch';
    return chat(
      id,
      'deshi',
      title,
      folder: folder,
      status: ChatStatus(
        busy: id == 'b',
        currentModel: ConfigValue(
          value: '$group/$id',
          name: name,
          group: group,
        ),
      ),
    )..worktree = Worktree(repo: repo, path: folder, branch: 'nushi/$branch');
  }

  return [
    row('a', 'Restore map zoom', 'zoom-ui', 'chatgpt', 'Lark 3.2'),
    row('b', 'Cache offline maps', 'offline', 'api.fireworks.ai', 'Finch XL'),
    row('c', 'Export routes', 'gpx-out', 'openai', 'Lark 3.2')..done = true,
    chat(
      'd',
      'claude',
      'Review map colors',
      folder: repo,
      status: ChatStatus(
        currentModel: ConfigValue(value: 'pine', name: 'Pine 4'),
      ),
    ),
    chat('e', 'deshi', 'Snap pins to trails', folder: repo),
  ];
}

void main() {
  setUpAll(loadFonts);

  for (final width in [235.0, 260.0, 340.0]) {
    for (final tokens in renderThemes) {
      final suffix = '${width.toInt()}_${tokens.name}';
      testWidgets('sidebar models leave the branch in place, $suffix', (
        tester,
      ) async {
        final (d, _) = await arrangedSidebar(
          tester,
          width: width,
          tokens: tokens == Brightness.dark ? tokyoNightDark : tokyoNightLight,
          chats: _modelChats(),
        );
        d.select('a');
        await tester.pumpAndSettle();
        const title = 'Restore map zoom';
        const label = 'Lark 3.2 via ChatGPT';
        Rect rect(String text) => tester.getRect(find.text(text));
        Finder row(String title) => find.ancestor(
          of: find.text(title),
          matching: find.byType(SidebarRow),
        );
        final before = rect(title);
        final branch = rect('zoom-ui');
        expect(find.text(label), findsNothing);
        sidebarShows.toggle(RowPart.model);
        await tester.pumpAndSettle();
        expect(rect(title).width, before.width);
        expect(rect('zoom-ui').left, branch.left);
        expect(rect(label).left, before.left);
        expect(rect(label).right, closeTo(branch.right, 0.01));
        expect(rect(label).top, greaterThanOrEqualTo(rect(title).bottom));
        final mark = find.descendant(
          of: row(title),
          matching: find.byType(AgentMark),
        );
        expect(tester.getCenter(mark).dy, closeTo(rect(title).center.dy, 1));
        expect(tester.getSize(row(title)).height, 48 + Sidebar.rowGap);
        expect(
          tester.getSize(row('Snap pins to trails')).height,
          34 + Sidebar.rowGap,
        );
        expect(find.text('Finch XL via Fireworks'), findsOne);
        expect(find.text('Lark 3.2 via OpenAI'), findsOne);
        expect(find.text('Pine 4'), findsOne);
        expect(d.chats['b']!.loaded, isFalse);
        await render(
          tester,
          find.byKey(const Key('shot')),
          'sidebar_models_$suffix',
        );
        await closeView(tester, d);
      }, variant: onMac);

      testWidgets(
        'archived chats keep their titles and space between labels, $suffix',
        (tester) async {
          const folder = 'greenhouse-inventory-synchronization';
          const key = 'GREENHOUSE-135767';
          final (d, _) = await arrangedSidebar(
            tester,
            width: width,
            tokens: tokens == Brightness.dark ? Tokens.dark : Tokens.light,
            chats: [
              chat('z', 'codex', 'Sort the harvest', folder: '/tmp/orchard'),
              chat('a', 'claude', 'Fix cart search', folder: '/tmp/$folder')
                ..archived = true,
              chat('b', 'claude', 'Test sync', folder: '/tmp/orchard')
                ..jiraKey = 'SEED-27'
                ..archived = true,
              chat(
                  'c',
                  'codex',
                  'Make the delivery time editable',
                  folder: '/tmp/$folder',
                )
                ..jiraKey = key
                ..archived = true,
            ],
          );
          await tester.tap(find.text('Archived  3'));
          await tester.pumpAndSettle();
          expect(tester.takeException(), isNull);
          Rect rect(String text) => tester.getRect(find.text(text).last);
          expect(rect('Fix cart search').width, greaterThan(80));
          expect(
            rect('Make the delivery time editable').width,
            greaterThan(40),
          );
          expect(rect(folder).left - rect(key).right, closeTo(6, 0.01));
          expect(
            rect('orchard').left - rect('SEED-27').right,
            closeTo(6, 0.01),
          );
          expect(rect(folder).right, lessThan(width));
          await render(
            tester,
            find.byKey(const Key('shot')),
            'archive_$suffix',
          );
          await closeView(tester, d);
        },
        variant: onMac,
      );
    }
  }

  testWidgets('model follows the active choice before and after opening', (
    tester,
  ) async {
    sidebarShows.value = {RowPart.model};
    final (d, fake) = await arrangedSidebar(tester, chats: _modelChats());
    final chat = d.chats['e']!;
    var seq = 0;
    Future<void> update(String current, {String pending = ''}) async {
      fake.emit(
        EventsResponse(
          chatId: 'e',
          seq: Int64(++seq),
          config: ChatConfig(
            options: [
              ConfigOption(
                category: 'model',
                id: 'engine',
                current: current,
                pending: pending,
                values: [
                  ConfigValue(
                    value: 'garden/oak',
                    name: 'Oak',
                    group: 'garden',
                  ),
                ],
              ),
            ],
          ),
        ),
      );
      await tester.pumpAndSettle();
    }

    const later = 'bakery/rye-large-with-a-very-long-name';
    await update('garden/oak', pending: later);
    expect(chat.loaded, isFalse);
    expect(chat.config, isEmpty);
    expect(
      tester.getTopLeft(find.text('Oak via garden')).dx,
      tester.getTopLeft(find.text('Snap pins to trails')).dx,
    );
    d.select('e');
    await tester.pumpAndSettle();
    expect(chat.loaded, isTrue);
    await update(later);
    const label = 'rye-large-with-a-very-long-name via bakery';
    expect(find.byTooltip(label), findsOne);
    expect(
      tester.widget<Text>(find.text(label)).overflow,
      TextOverflow.ellipsis,
    );
    await update('', pending: 'garden/oak');
    expect(find.text(label), findsNothing);
    expect(find.text('Oak via garden'), findsNothing);
    await closeView(tester, d);
  }, variant: onMac);

  test('saved model IDs keep the provider only for known qualifiers', () {
    String label(String agent, String id) =>
        modelAndProvider(agent, ConfigValue(value: id));
    expect(
      label('deshi', 'api.fireworks.ai/accounts/farm/routers/rye'),
      'rye (Router) via Fireworks',
    );
    expect(label('ante', 'garden\u001foak'), 'oak via garden');
    for (final agent in ['pi', 'pig', 'omp', 'opencode']) {
      expect(label(agent, 'garden/pine/plus'), 'pine/plus via garden');
    }
    expect(
      modelAndProvider(
        'opencode',
        ConfigValue(value: 'garden/oak', name: 'garden/Oak'),
      ),
      'Oak via garden',
    );
    expect(label('codex', 'pine/plus'), 'pine/plus');
  });

  // Reported: "New chat looks a little weird it's all the way to the left."
  for (final width in [1700.0, 720.0]) {
    testWidgets('New chat is centred in its button (${width.toInt()} wide)', (
      tester,
    ) async {
      viewport(tester, Size(width, 600));
      // Idle ones, so pumpAndSettle settles.
      final d = await FakeDaemon([
        for (final c in sidebarChats)
          if (!c.status.busy) c,
      ]).connect(tester);
      await tester.pumpWidget(NushiApp(daemon: d));
      await tester.pumpAndSettle();
      // The sidebar's (the empty pane has one too).
      final button = find.descendant(
        of: find.byType(Sidebar),
        matching: find.widgetWithText(WideButton, 'New chat'),
      );
      final box = tester.getRect(button);
      final icon = tester.getRect(
        find.descendant(of: button, matching: find.byIcon(Icons.add)),
      );
      // The label, then its key.
      final label = tester.getRect(
        find.descendant(of: button, matching: find.text('⌘N')),
      );
      // The icon at its start, the key's cap at its end, as far in.
      expect(icon.left - box.left, 12);
      expect(box.right - label.right, closeTo(13, 1));
      expect(label.left, greaterThan(box.center.dx));
      // A card's fill, not the accent: that is for the one action of a card.
      expect(box.height, WideButton.height);
      d.dispose();
    }, variant: onMac);
  }

  // An idle app's sidebar goes on with the clock: the ages its rows show,
  // and the Date groups past midnight.
  testWidgets('the rows’ ages and the Date groups follow the clock', (
    tester,
  ) async {
    viewport(tester, const Size(1200, 700));
    // The fake's chats count from fixtureNow, noon on the 29th.
    final noon = fixtureNow;
    sidebarShows.value = {...defaultRowParts, RowPart.time};
    final d = await FakeDaemon([
      chat('a', 'claude', 'Fix the login redirect', age: 2),
    ]).connect(tester);
    await tester.pumpWidget(NushiApp(daemon: d));
    await tester.pumpAndSettle();
    expect(find.text('2m'), findsOneWidget);
    clock = () => noon.add(const Duration(hours: 3));
    // The list built again within the minute (the chats changed): the
    // minute isn't started over, so the ages still move on it.
    await tester.pump(const Duration(seconds: 40));
    d.listChanged();
    await tester.pump(const Duration(seconds: 20));
    expect(find.text('3h'), findsOneWidget);

    sidebarShows.value = defaultRowParts;
    sidebarGroupBy.value = GroupBy.date;
    await tester.pumpAndSettle();
    expect(find.text('Today'), findsOneWidget);
    clock = () => DateTime(2026, 10, 30, 0, 30);
    await tester.pump(const Duration(minutes: 1));
    await tester.pumpAndSettle();
    expect(find.text('Today'), findsNothing);
    expect(find.text('Yesterday'), findsOneWidget);
    await closeView(tester, d);
  }, variant: onMac);
}

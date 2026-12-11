import 'package:diff_view/diff_view.dart';
import 'package:fixnum/fixnum.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/changes/changes_bar.dart';
import 'package:nushi/changes/changes_span.dart';
import 'package:nushi/changes/move_chat_here.dart';
import 'package:nushi/changes/push_button.dart';
import 'package:nushi/chats/chat.dart';
import 'package:nushi/controls/controls.dart';
import 'package:nushi/controls/folder_button.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/main.dart';
import 'package:nushi/settings/settings.dart';

import 'fake_daemon.dart';
import 'harness.dart';
import 'worktree_follow_fixture.dart';

// Move chat here from Changes (ADR 0150's amendment of 2026-12-11): where
// the chat's commits are said, and in the bar while a related worktree
// shows read only.

/// The app on the Changes tab.
Future<(FakeDaemon, Daemon)> _open(
  WidgetTester tester, {
  required List<RelatedWorktree> related,
  ChatStatus? status,
}) async {
  showDetails.value = false;
  final (fake, d) = await openFollow(tester, related: related, status: status);
  d.chats['c']!.tab.value = ChatTab.changes;
  await tester.pumpAndSettle();
  return (fake, d);
}

/// Move chat here, in the bar or in the note.
Finder _move({bool bar = false}) => bar
    ? find.descendant(
        of: find.byType(ChangesBar),
        matching: find.byType(MoveChatHere),
      )
    : find.byType(MoveChatHere);

Button _button(WidgetTester tester, Finder move) => tester.widget<Button>(
  find.descendant(of: move, matching: find.byType(Button)),
);

/// The daemon says the chat moved into the agent's worktree.
void _moved(FakeDaemon fake) => fake.emit(
  EventsResponse(
    chat: chat('c', 'claude', 'Paginate the feed', folder: followAgentFolder)
      ..worktree = Worktree(
        repo: followRepo,
        path: followAgentFolder,
        branch: 'feed-pagination',
        base: 'origin/main',
        found: true,
      ),
  ),
);

/// Waits for the diff's code colours, which come from an isolate, so a
/// render draws them.
Future<void> _coloured(WidgetTester tester) async {
  DiffLineSource lines() {
    final split = find.byType(SideBySideDiff);
    return split.evaluate().isNotEmpty
        ? tester.widget<SideBySideDiff>(split).controller.lines
        : tester.widget<UnifiedDiff>(find.byType(UnifiedDiff)).controller.lines;
  }

  await untilReal(
    tester,
    () => lines().lineAt(PaneSide.neu, 0)!.syntax.isNotEmpty,
  );
  await tester.pump();
}

void main() {
  setUpAll(loadFonts);

  testWidgets('where the commits are said, Move chat here asks, with the new '
      'session said, then moves the chat there', (tester) async {
    final (fake, d) = await _open(tester, related: [followFeed]);
    expect(_move(), findsOne);
    await tester.tap(buttonLabeled(MoveChatHere.label));
    await tester.pumpAndSettle();
    expect(find.text('Move to the worktree of feed-pagination?'), findsOne);
    expect(
      find.textContaining(
        'The chat goes on in ${tildePath(followAgentFolder)}, on '
        'feed-pagination, in a '
        'new session; the current one stays as it was. The agent is told '
        'with the next message.',
      ),
      findsOne,
    );
    await tester.tap(find.widgetWithText(Button, 'Move'));
    await tester.pumpAndSettle();
    final moved = fake.calls.whereType<MoveChatRequest>().single;
    expect(
      [moved.chatId, moved.folder, moved.worktree],
      ['c', followAgentFolder, false],
    );
    // The note goes with the move, and its files' list takes the keys.
    _moved(fake);
    await tester.pumpAndSettle();
    expect(find.byType(MoveChatHere), findsNothing);
    expect(FocusManager.instance.primaryFocus?.debugLabel, 'changed files');
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets("a worktree shown read only has it in the bar, in Push's "
      "place; after the move Changes is back on the chat's folder", (
    tester,
  ) async {
    final (fake, d) = await _open(tester, related: [followFeed]);
    double scopes() => tester
        .getRect(
          find.descendant(
            of: find.byType(ChangesBar),
            matching: find.byWidgetPredicate((w) => w is Segmented),
          ),
        )
        .left;
    final at = scopes(); // beside the menu's Chat's folder
    await tester.tap(buttonLabeled('Show its changes'));
    await tester.pumpAndSettle();
    expect(_move(bar: true), findsOne);
    expect(find.byType(PushButton), findsNothing);
    final label = find.descendant(
      of: find.byType(ChangesBar),
      matching: find.text('feed-pagination'),
    );
    expect(label, findsOne);

    await tester.tap(_move(bar: true));
    await tester.pumpAndSettle();
    await tester.tap(find.widgetWithText(Button, 'Move'));
    await tester.pumpAndSettle();
    _moved(fake);
    await tester.pumpAndSettle();
    // The keys are the file list's again: the press's control is gone.
    expect(FocusManager.instance.primaryFocus?.debugLabel, 'changed files');
    final c = d.chats['c']!;
    expect(c.folder, followAgentFolder);
    expect(c.related.shown, isNull);
    expect(_move(), findsNothing);
    // Its own branch's Push again, the agent's commits its own.
    expect(find.byType(PushButton), findsOne);
    expect(find.textContaining('page.go'), findsOne);
    // The record of the folder it's in now is left out, and the menu
    // stays where it was, reading the chat's folder: the bar doesn't shift.
    expect(c.relatedElsewhere, isEmpty);
    expect(label, findsNothing);
    expect(find.text("Chat's folder"), findsOne);
    expect(scopes(), at);
    // Open, it holds that row alone. Elsewhere feed-pagination is the
    // chat's branch now (Environment, the sidebar).
    final named = find.text('feed-pagination').evaluate().length;
    await tester.tap(find.text("Chat's folder"));
    await tester.pumpAndSettle();
    // Its row names the branch the chat's folder has now.
    expect(find.text("Chat's folder   feed-pagination"), findsOne);
    expect(find.text('Related worktrees'), findsNothing);
    expect(find.text('feed-pagination'), findsNWidgets(named));
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets("after the move the menu reads the chat's folder and leaves "
      'out the one it runs in', (tester) async {
    final docs = followWorktree('docs-refresh', own: false, call: 'agent1');
    final (fake, d) = await _open(tester, related: [docs, followFeed]);
    await tester.tap(buttonLabeled('Show its changes'));
    await tester.pumpAndSettle();
    _moved(fake);
    await tester.pumpAndSettle();
    // Elsewhere it names the chat's branch now (the sidebar, Environment).
    final named = find.text('feed-pagination').evaluate().length;
    await tester.tap(find.text("Chat's folder"));
    await tester.pumpAndSettle();
    expect(find.text('docs-refresh'), findsOne);
    expect(find.text('feed-pagination'), findsNWidgets(named));
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets("after the move the chat's old folder is under Other "
      'worktrees', (tester) async {
    final (fake, d) = await _open(tester, related: [followFeed]);
    // As git lists them, the one the folder asked about is current.
    fake.on(
      (input) => switch (input) {
        ListBranchesRequest(folder: final f) => ListBranchesResponse(
          worktrees: [
            for (final (path, branch) in [
              (followRepo, 'main'),
              (followChatFolder, 'nushi/paginate-feed'),
              (followAgentFolder, 'feed-pagination'),
            ])
              GitWorktree(
                path: path,
                branch: branch,
                main: path == followRepo,
                current: path == f,
              ),
          ],
        ),
        _ => null,
      },
    );
    await tester.tap(buttonLabeled('Show its changes'));
    await tester.pumpAndSettle();
    await tester.tap(_move(bar: true));
    await tester.pumpAndSettle();
    await tester.tap(find.widgetWithText(Button, 'Move'));
    await tester.pumpAndSettle();
    _moved(fake);
    await tester.pumpAndSettle();
    await tester.tap(find.text("Chat's folder"));
    await tester.pumpAndSettle();
    final heading = find.text('Other worktrees');
    final old = find.text('nushi/paginate-feed');
    expect(heading, findsOne);
    expect(old, findsOne);
    expect(
      tester.getTopLeft(old).dy,
      greaterThan(tester.getTopLeft(heading).dy),
    );
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a scope picked for the old folder goes with the move: '
      "Changes opens on Branch, the moved-into branch's commits", (
    tester,
  ) async {
    final (fake, d) = await _open(tester, related: [followFeed]);
    // The agent's worktree has nothing uncommitted, only its commits.
    fake.on(
      (input) => switch (input) {
        GetFolderStatusRequest(folder: followAgentFolder, base: '') =>
          GetFolderStatusResponse(
            git: true,
            branch: 'feed-pagination',
            defaultBase: 'origin/main',
          ),
        GetDiffRequest(folder: followAgentFolder, base: '') =>
          GetDiffResponse(),
        _ => null,
      },
    );
    final c = d.chats['c']!..scope = Scope.uncommitted.name;
    await tester.pumpAndSettle();
    await tester.tap(buttonLabeled(MoveChatHere.label));
    await tester.pumpAndSettle();
    await tester.tap(find.widgetWithText(Button, 'Move'));
    await tester.pumpAndSettle();
    _moved(fake);
    await tester.pumpAndSettle();
    expect(c.scope, isNull);
    final scopes = tester.widget<Segmented<Scope>>(
      find.descendant(
        of: find.byType(ChangesBar),
        matching: find.byType(Segmented<Scope>),
      ),
    );
    expect(scopes.value, Scope.branch);
    expect(find.text('No changes'), findsNothing);
    expect(find.textContaining('page.go'), findsOne);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('off while the agent works, saying when; then on, in place', (
    tester,
  ) async {
    final (fake, d) = await _open(
      tester,
      related: [followFeed],
      status: ChatStatus(busy: true),
    );
    final note = _button(tester, _move());
    expect(note.onPressed, isNull);
    expect(note.tooltip, 'Once the agent is done');
    final at = tester.getRect(_move());
    fake.emit(EventsResponse(chatId: 'c', seq: Int64(9), status: ChatStatus()));
    await tester.pumpAndSettle();
    expect(_button(tester, _move()).onPressed, isNotNull);
    expect(tester.getRect(_move()), at);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a removed worktree shown: off, saying so', (tester) async {
    final gone = followWorktree('feed-pagination', state: 'removed');
    final (_, d) = await _open(tester, related: [gone]);
    final related = d.chats['c']!.related;
    related.pick(related.keyOf(gone));
    await tester.pumpAndSettle();
    final bar = _button(tester, _move(bar: true));
    expect(bar.onPressed, isNull);
    expect(bar.tooltip, 'The worktree was removed');
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets("an older daemon's records (no own mark): nothing said, but "
      "the menu's pick still offers the move", (tester) async {
    final older = followWorktree('feed-pagination', own: false);
    final (_, d) = await _open(tester, related: [older]);
    expect(find.text("No changes in the chat's folder"), findsNothing);
    await tester.tap(find.text("Chat's folder"));
    await tester.pumpAndSettle();
    await tester.tap(find.text('feed-pagination').last);
    await tester.pumpAndSettle();
    expect(_button(tester, _move(bar: true)).onPressed, isNotNull);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a narrow bar: its icon alone, its words in its tooltip', (
    tester,
  ) async {
    showDetails.value = false;
    final (_, d) = await openFollow(
      tester,
      related: [followFeed],
      size: const Size(720, 900),
    );
    d.chats['c']!.tab.value = ChatTab.changes;
    await tester.pumpAndSettle();
    await tester.tap(buttonLabeled('Show its changes'));
    await tester.pumpAndSettle();
    final bar = _button(tester, _move(bar: true));
    expect(bar.label, '');
    expect(bar.icon, isNotNull);
    expect(bar.tooltip, startsWith('${MoveChatHere.label}\n\n'));
    expectTextInside(tester, 720);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('none for an archived chat or a side chat', (tester) async {
    final d = await FakeDaemon([
      chat('c', 'claude', 'Paginate the feed', folder: followChatFolder),
    ]).connect(tester);
    final c = d.chats['c']!;
    expect(offersMoveHere(c, d), isTrue);
    final side = ChatState('s', followChatFolder);
    c.side.value = side;
    expect(offersMoveHere(side, d), isFalse);
    expect(offersMoveHere(c..archived = true, d), isFalse);
    d.dispose();
  });

  // The flow as designed (design 2026-12-11, worktree-follow): where the
  // commits are, the widget's row, the worktree read only with Move chat
  // here, its question, and the chat after the move.
  for (final b in renderThemes) {
    for (final width in [1700.0, 720.0]) {
      final w = width.toInt();
      Future<void> shot(WidgetTester tester, String name) =>
          render(tester, find.byType(NushiApp), '${name}_${w}_${b.name}');

      renderTest('the flow, $w wide, ${b.name}', (tester) async {
        sidebarHidden.value = width == 1700;
        showDetails.value = true;
        final (fake, d) = await openFollow(
          tester,
          related: [followFeed],
          size: Size(width, 900),
          brightness: b,
        );
        final c = d.chats['c']!;
        await shot(tester, 'side_panel_row');
        c.tab.value = ChatTab.changes;
        await tester.pumpAndSettle();
        await shot(tester, 'empty_state');
        await tester.tap(buttonLabeled('Show its changes'));
        await tester.pumpAndSettle();
        await _coloured(tester);
        await shot(tester, 'read_only_move');
        await tester.tap(_move(bar: true));
        await tester.pumpAndSettle();
        await shot(tester, 'confirm');
        await tester.tap(find.widgetWithText(Button, 'Move'));
        await tester.pumpAndSettle();
        _moved(fake);
        await tester.pumpAndSettle();
        await _coloured(tester);
        await shot(tester, 'after_move');
        c.tab.value = ChatTab.chat;
        await tester.pumpAndSettle();
        await shot(tester, 'after_move_chat');
        await closeView(tester, d);
      }, variant: onMac);
    }
  }
}

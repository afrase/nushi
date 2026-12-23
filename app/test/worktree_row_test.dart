import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/chats/chat.dart';
import 'package:nushi/chats/panel_widgets.dart';
import 'package:nushi/controls/controls.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/worktrees/worktree.dart';
import 'package:nushi/worktrees/worktree_menu.dart';

import 'fake_daemon.dart';
import 'harness.dart';

final String _repo = '${Platform.environment['HOME']}/code/bakery';
final String _rye = '$_repo/.worktrees/quiet-loaf';
final String _oven = '$_repo/.worktrees/warm-oven';

/// A new chat in the bakery repository, on main or in the worktree [at],
/// which it moves between as the app asks.
FakeDaemon _bakery({String? at}) {
  var path = at;
  const branches = {'quiet-loaf': 'rye-starter', 'warm-oven': 'oven-timer'};
  String branch(String p) => branches[p.split('/').last]!;
  Chat chat() => Chat(
    id: 'c',
    agent: 'claude',
    title: 'Feed the starter',
    folder: path ?? _repo,
    worktree: path == null
        ? null
        : Worktree(
            repo: _repo,
            path: path,
            branch: branch(path!),
            base: 'main',
            found: true,
          ),
  );
  final fake = FakeDaemon([chat()]);
  return fake
    ..answer = (input) {
      if (input is MoveChatRequest) {
        path = input.folder.contains('/.worktrees/') ? input.folder : null;
        fake.chats[0] = chat();
        fake.send(EventsResponse(chatId: 'c', chat: chat()));
        return MoveChatResponse();
      }
      return switch (input) {
        GetChatRequest() => GetChatResponse(chat: chat(), status: ChatStatus()),
        GetFolderStatusRequest() => GetFolderStatusResponse(
          git: true,
          branch: path == null ? 'main' : branch(path!),
          defaultBase: 'main',
        ),
        ListBranchesRequest() => ListBranchesResponse(
          branches: [
            GitBranch(name: 'main', worktree: _repo),
            GitBranch(name: 'rye-starter', worktree: _rye),
            GitBranch(name: 'oven-timer', worktree: _oven),
          ],
          worktrees: [
            GitWorktree(
              path: _repo,
              branch: 'main',
              main: true,
              current: path == null,
            ),
            for (final p in [_rye, _oven])
              GitWorktree(path: p, branch: branch(p), current: path == p),
          ],
        ),
        _ => null,
      };
    };
}

final Finder _environment = find.widgetWithText(PanelWidget, 'Environment');

/// The Environment widget's menu showing [value].
Finder _field(String value) => find.descendant(
  of: _environment,
  matching: find.widgetWithText(MenuField, value),
);

/// The new chat's chip under the box, showing [value].
Finder _chip(String value) =>
    find.descendant(of: find.byType(NewChatBar), matching: find.text(value));

/// A menu row by its label (its detail follows it in the same text).
Finder _row(String label) => find.ancestor(
  of: find.textContaining(RegExp('^${RegExp.escape(label)}(\\s|\$)')),
  matching: find.byType(MenuItemButton),
);

Finder _checkedRow(String label) =>
    find.descendant(of: _row(label), matching: find.byIcon(Icons.check));

Future<void> _press(WidgetTester tester, Finder f) async {
  await tester.tap(f);
  await tester.pumpAndSettle();
}

String _movedTo(FakeDaemon fake) {
  final r = fake.calls.whereType<MoveChatRequest>().last;
  return r.worktree ? 'new from ${r.folder}' : r.folder;
}

void main() {
  setUpAll(loadFonts);

  testWidgets('a wrong worktree is changed in the same menu, in the same '
      'place, and None goes back to the repository', (tester) async {
    final fake = _bakery();
    final d = await openApp(tester, fake);
    final place = tester.getTopRight(_field('None'));
    expect(find.text('New worktree'), findsNothing); // no switch, no chip
    expect(find.text('Base'), findsNothing);

    await _press(tester, _field('None'));
    expect(_checkedRow('None'), findsOneWidget);
    await _press(tester, _row('quiet-loaf'));
    expect(_movedTo(fake), _rye);
    expect(tester.getTopRight(_field('quiet-loaf')), place);
    expect(find.text('Base'), findsOneWidget);

    // The same rows, the one it's in checked.
    await _press(tester, _field('quiet-loaf'));
    for (final l in ['None', 'New worktree…', 'quiet-loaf', 'warm-oven']) {
      expect(_row(l), findsOneWidget, reason: l);
    }
    expect(_checkedRow('quiet-loaf'), findsOneWidget);
    expect(_checkedRow('None'), findsNothing);
    await _press(tester, _row('warm-oven'));
    expect(_movedTo(fake), _oven);
    expect(tester.getTopRight(_field('warm-oven')), place);

    await _press(tester, _field('warm-oven'));
    await _press(tester, _row('None'));
    expect(_movedTo(fake), _repo);
    expect(tester.getTopRight(_field('None')), place);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('in a worktree the Branch row is its branch and Rename, not a '
      'menu', (tester) async {
    final d = await openApp(tester, _bakery(at: _rye));
    expect(_field('rye-starter'), findsNothing);
    expect(
      find.descendant(of: _environment, matching: find.text('rye-starter')),
      findsOneWidget,
    );
    expect(find.byTooltip('Rename branch…'), findsOneWidget);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('the chip under the box has the same menu', (tester) async {
    final fake = _bakery();
    final d = await openApp(tester, fake);
    await _press(tester, _chip('No worktree'));
    await _press(tester, _row('warm-oven'));
    expect(_movedTo(fake), _oven);
    await _press(tester, _chip('warm-oven'));
    expect(_checkedRow('warm-oven'), findsOneWidget);
    await _press(tester, _row('New worktree…'));
    expect(_movedTo(fake), 'new from $_repo');
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a chat in a folder inside the repository goes back to that '
      'folder', (tester) async {
    final fake = _bakery(at: _rye);
    final d = await fake.connect(tester);
    final chat = ChatState('c', '$_rye/recipes')
      ..worktree = Worktree(repo: _repo, path: _rye, branch: 'rye-starter')
      ..load(GetChatResponse());
    await tester.pumpWidget(themed(NewChatBar(chat: chat, daemon: d)));
    await tester.pumpAndSettle();
    await _press(tester, _chip('quiet-loaf'));
    await _press(tester, _row('None'));
    expect(_movedTo(fake), '$_repo/recipes');
    await closeView(tester, d);
  });

  test('worktrees whose folders share a name are told apart', () {
    final list = ListBranchesResponse(
      worktrees: [
        GitWorktree(path: '/src/bakery', main: true),
        GitWorktree(path: '/wt/rye/bakery'),
        GitWorktree(path: '/wt/oat/bakery'),
        GitWorktree(path: '/wt/plum'),
      ],
    );
    expect(worktreeName('/wt/rye/bakery', list), 'rye/bakery');
    expect(worktreeName('/wt/plum', list), 'plum');
    expect(worktreeName('/wt/rye/bakery', null), 'bakery');
  });

  // The window with a new chat in the repository, in a worktree, and with
  // the row's menu open in each (`make renders`).
  for (final width in [1700.0, 1140.0]) {
    for (final b in renderThemes) {
      for (final (name, at) in [('none', null), ('in', _rye)]) {
        renderTest('worktree row $name ${width.round()} ${b.name}', (
          tester,
        ) async {
          final d = await openApp(
            tester,
            _bakery(at: at),
            size: Size(width, 760),
            brightness: b,
          );
          final file = 'worktree_row_${name}_${width.round()}_${b.name}';
          await render(tester, find.byType(MaterialApp), file);
          await _press(tester, _field(at == null ? 'None' : 'quiet-loaf'));
          await render(tester, find.byType(MaterialApp), '${file}_open');
          await _press(tester, find.byType(MaterialApp));
          await _press(
            tester,
            _chip(at == null ? 'No worktree' : 'quiet-loaf'),
          );
          await render(tester, find.byType(MaterialApp), '${file}_chip');
          await closeView(tester, d);
        }, variant: onMac);
      }
    }
  }
}

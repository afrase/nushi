import 'dart:async';

import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/agents/agents.dart';
import 'package:nushi/agents/mcp/mcp_form.dart';
import 'package:nushi/agents/mcp/mcp_servers.dart';
import 'package:nushi/agents/shell_env_line.dart';
import 'package:nushi/chats/chat_menu.dart';
import 'package:nushi/chats/chat_view.dart';
import 'package:nushi/composer/draft.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/github/pulls/pull_link.dart';
import 'package:nushi/github/pulls/pull_link_dialog.dart';
import 'package:nushi/motion/motion.dart';
import 'package:nushi/settings/settings.dart';
import 'package:nushi/theme/theme.dart';
import 'package:nushi/transcript/cards.dart';
import 'package:nushi/transcript/questions/question_card.dart';
import 'package:nushi/worktrees/branch_dialogs.dart';

import 'fake_daemon.dart';
import 'github_fixture.dart' show item, testRepo;
import 'harness.dart';
import 'session_fixtures.dart';

// To look at (`make renders`, ADR 0153): the buttons whose press runs a
// call, at rest and while it runs (past Waits.loading), wide and at the
// narrowest window: a dialog's action (Rename branch, Delete), a card's
// answers (a permission, a question), Settings' Reload, and the session
// search's waiting words, Link pull request and the MCP form's Add (their
// Cancel off meanwhile).

const _repo = '/Users/me/greenhouse';
const _wt = '$_repo/.worktrees/water-the-ferns';

/// [child] alone in a window of the app's base, [width] wide.
Future<void> _alone(WidgetTester tester, double width, Widget child) async {
  viewport(tester, Size(width, 520));
  await tester.pumpWidget(
    themed(
      Builder(
        builder: (context) => ColoredBox(
          color: NushiTheme.of(context).t.base,
          child: Align(
            alignment: Alignment.topCenter,
            child: Padding(
              padding: const EdgeInsets.all(24),
              child: SizedBox(
                width: width > 1000 ? 760 : 640,
                child: Column(
                  mainAxisSize: MainAxisSize.min,
                  children: [child],
                ),
              ),
            ),
          ),
        ),
      ),
      still: true,
      banner: false,
    ),
  );
  await tester.pumpAndSettle();
}

/// Draws the window as `<name>-rest`, presses [label] (the last that
/// shows it: a dialog's, over the window), and draws it again
/// once the call has run past [Waits.loading], as `<name>-running`.
Future<void> _restAndRunning(
  WidgetTester tester,
  String name,
  String label,
) async {
  await render(tester, find.byType(MaterialApp), '$name-rest');
  await tester.tap(find.text(label).last);
  await tester.pump();
  await tester.pump(Waits.loading + const Duration(milliseconds: 1));
  await render(tester, find.byType(MaterialApp), '$name-running');
}

void main() {
  setUpAll(loadFonts);
  rendersOnly();

  for (final width in const [1700.0, 720.0]) {
    final w = width.toInt();

    renderTest('Rename branch, $w', (tester) async {
      final held = Completer<RenameBranchResponse>();
      final c = chat('c', 'claude', 'Water the ferns', folder: _wt)
        ..worktree = Worktree(
          repo: _repo,
          path: _wt,
          branch: 'nushi/water-the-ferns',
          base: 'main',
        );
      final fake = FakeDaemon([c])
        ..on((input) => input is RenameBranchRequest ? held.future : null);
      showDetails.value = false;
      final d = await openApp(tester, fake, size: Size(width, 700));
      unawaited(
        renameBranch(tester.element(find.byType(ChatView)), d.chats['c']!, d),
      );
      await tester.pumpAndSettle();
      await tester.enterText(find.byType(TextField).last, 'nushi/ferns');
      await tester.pump();
      await _restAndRunning(tester, 'rename-$w', 'Rename');
      held.complete(RenameBranchResponse());
      await tester.pumpAndSettle();
      await closeView(tester, d);
    }, variant: onMac);

    renderTest('Delete chat, $w', (tester) async {
      final held = Completer<DeleteChatResponse>();
      final c = chat('c', 'claude', 'Water the ferns', folder: _wt);
      final fake = FakeDaemon([c])
        ..on(
          (input) => switch (input) {
            PlanDeleteChatRequest() => PlanDeleteChatResponse(
              deletesHistory: true,
            ),
            DeleteChatRequest() => held.future,
            _ => null,
          },
        );
      showDetails.value = false;
      final d = await openApp(tester, fake, size: Size(width, 700));
      FocusManager.instance.primaryFocus?.unfocus();
      unawaited(
        showDeleteChat(tester.element(find.byType(ChatView)), d.chats['c']!, d),
      );
      await tester.pumpAndSettle();
      await _restAndRunning(tester, 'delete-$w', 'Delete');
      held.complete(DeleteChatResponse());
      await tester.pumpAndSettle();
      await closeView(tester, d);
    }, variant: onMac);

    renderTest('a permission card, $w', (tester) async {
      final held = Completer<void>();
      await _alone(
        tester,
        width,
        PermissionCard(
          Item(
            id: 'p',
            kind: ItemKind.ITEM_KIND_PERMISSION,
            status: 'pending',
            title: 'npm run build',
            options: [
              Option(id: 'y', name: 'Allow once'),
              Option(id: 'a', name: 'Always allow'),
              Option(id: 'n', name: 'Deny'),
            ],
          ),
          onAnswer: (_) => held.future,
        ),
      );
      await _restAndRunning(tester, 'permission-$w', 'Allow once');
      held.complete();
      await tester.pumpAndSettle();
    }, variant: onMac);

    renderTest('a question card, $w', (tester) async {
      final held = Completer<void>();
      await _alone(
        tester,
        width,
        QuestionCard(
          Item(
            id: 'q',
            kind: ItemKind.ITEM_KIND_QUESTION,
            status: 'pending',
            fields: [
              Field(
                id: 'question_0',
                title: 'Which pot should the fern go in?',
                type: FieldType.FIELD_TYPE_TEXT,
              ),
            ],
          ),
          agent: 'Claude',
          draft: QuestionDraft(),
          onAnswer: (_) => held.future,
        ),
      );
      await tester.enterText(find.byType(TextField), 'The blue one');
      await tester.pump();
      await _restAndRunning(tester, 'question-$w', 'Send');
      held.complete();
      await tester.pumpAndSettle();
    }, variant: onMac);

    renderTest("Settings' Reload, $w", (tester) async {
      final held = Completer<ListAgentsResponse>();
      final fake = FakeDaemon(const [])
        ..on((input) => input is ListAgentsRequest ? held.future : null);
      final d = await fake.connect(tester);
      shellEnvironment.value = ShellEnvironment(
        shell: '/bin/zsh',
        readUnixMs: msAgo(const Duration(minutes: 12)),
      );
      await _alone(tester, width, ShellEnvLine(d.client));
      await _restAndRunning(tester, 'reload-$w', 'Reload');
      held.complete(ListAgentsResponse());
      await tester.pumpAndSettle();
      shellEnvironment.value = null;
      await closeView(tester, d);
    }, variant: onMac);

    renderTest('Link pull request, $w', (tester) async {
      final held = Completer<GetGitHubPullResponse>();
      final c = chat('c', 'claude', 'Water the ferns', folder: _repo);
      final fake = FakeDaemon([c])
        ..on(
          (input) => switch (input) {
            GetGitHubPullRequest() => held.future,
            FindChatPullRequest() => FindChatPullResponse(),
            ListGitHubInboxRequest() => ListGitHubInboxResponse(
              mine: [item(14, 'Water the ferns on a timer')],
              review: [item(11, 'Move the cacti to the sunny shelf')],
            ),
            _ => null,
          },
        );
      showDetails.value = false;
      final d = await openApp(tester, fake, size: Size(width, 700));
      final cp = ChatPull.of(d, d.chats['c']!)
        ..found = FindChatPullResponse(host: 'github.com', repo: testRepo);
      unawaited(linkPull(tester.element(find.byType(ChatView)), cp));
      await tester.pumpAndSettle();
      await tester.enterText(find.byType(TextField).last, '12');
      await tester.pump();
      await _restAndRunning(tester, 'link-$w', 'Link');
      held.complete(
        GetGitHubPullResponse(
          pull: GitHubPull(item: item(12, 'Repot the fern')),
        ),
      );
      await tester.pumpAndSettle();
      await closeView(tester, d);
    }, variant: onMac);

    renderTest("the MCP form's Add, $w", (tester) async {
      final held = Completer<AddMcpServerResponse>();
      final c = chat('c', 'claude', 'Water the ferns', folder: _repo);
      final fake = FakeDaemon([c])
        ..on((input) => input is AddMcpServerRequest ? held.future : null);
      showDetails.value = false;
      final d = await openApp(tester, fake, size: Size(width, 700));
      unawaited(
        mcpForm(
          tester.element(find.byType(ChatView)),
          McpServers.of(d, _repo, agent: 'claude'),
        ),
      );
      await tester.pumpAndSettle();
      final fields = find.descendant(
        of: find.byType(Dialog),
        matching: find.byType(TextField),
      );
      await tester.enterText(fields.at(0), 'seed-catalog');
      await tester.enterText(fields.at(1), 'seeds-mcp');
      await tester.pump();
      await _restAndRunning(tester, 'mcp-add-$w', 'Add');
      held.complete(AddMcpServerResponse());
      await tester.pumpAndSettle();
      await closeView(tester, d);
    }, variant: onMac);

    renderTest('the session search, $w', (tester) async {
      viewport(tester, Size(width, 700));
      final (fake, d, _, _) = await pumpSessionList(tester);
      fake.searches = sessionHits;
      await typeIn(tester, 'flaky');
      await render(tester, find.byType(MaterialApp), 'search-$w-running');
      await tester.pump(const Duration(seconds: 1));
      await tester.pumpAndSettle();
      await closeView(tester, d);
    }, variant: onMac);
  }
}

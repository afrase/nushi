import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/chats/chat.dart';
import 'package:nushi/controls/toast.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/markdown/link_target.dart';
import 'package:nushi/markdown/markdown.dart';
import 'package:nushi/preview/preview.dart';
import 'package:nushi/transcript/file_links.dart';

import 'browser_fixture.dart';
import 'fake_daemon.dart';
import 'harness.dart';

// A link in an agent's reply opens what it points at, whatever it is: a
// web page, a mail address, a file in the chat's preview, or a toast that
// says why not. A file: link once opened nothing at all.
void main() {
  setUpAll(loadFonts);

  test('what a link points at', () {
    String of(String href) => switch (linkTarget(href)) {
      WebTarget(:final url) => 'web $url',
      MailTarget(:final url) => 'mail $url',
      FileTarget(:final path) => 'file $path',
      OtherTarget(:final href) => 'other $href',
    };
    for (final (href, want) in [
      ('https://bakery.example/menu', 'web https://bakery.example/menu'),
      ('http://localhost:5173/menu', 'web http://localhost:5173/menu'),
      ('mailto:orders@bakery.example', 'mail mailto:orders@bakery.example'),
      (
        'file:///Users/me/bakery/out/desktop.html',
        'file /Users/me/bakery/out/desktop.html',
      ),
      // The parser gives a destination percent-encoded.
      (
        'file:///Users/me/bakery/out/mobile%20preview.png',
        'file /Users/me/bakery/out/mobile preview.png',
      ),
      (
        'file://localhost/Users/me/bakery/out/tart.pdf',
        'file /Users/me/bakery/out/tart.pdf',
      ),
      (
        'file:///Users/me/bakery/src/oven.dart:12:3#L4',
        'file /Users/me/bakery/src/oven.dart',
      ),
      ('out/desktop.html', 'file out/desktop.html'),
      ('./out/caf%C3%A9.html', 'file ./out/café.html'),
      ('src/oven.dart:12', 'file src/oven.dart'),
      ('oven.dart:12', 'file oven.dart'),
      ('src/oven.dart#L12', 'file src/oven.dart'),
      ('out/menu.html?theme=dark', 'file out/menu.html'),
      ('/tmp/garden/plan.html', 'file /tmp/garden/plan.html'),
      ('~/garden/plan.html', 'file ~/garden/plan.html'),
      ('file://~/garden/plan%20b.html', 'file ~/garden/plan b.html'),
      ('~bread/a.md', 'file ~bread/a.md'),
      ('out/100%.txt', 'file out/100%.txt'),
      ('sandbox:/mnt/data/desktop.png', 'other sandbox:/mnt/data/desktop.png'),
      ('attachment:desktop.png', 'other attachment:desktop.png'),
      ('javascript:alert(1)', 'other javascript:alert(1)'),
      ('localhost:5173/menu', 'other localhost:5173/menu'),
      (
        'file://garden.example/share/plan.html',
        'other file://garden.example/share/plan.html',
      ),
      ('https:///no-host', 'other https:///no-host'),
      ('#ingredients', 'other #ingredients'),
      ('', 'other '),
    ]) {
      expect(of(href), want, reason: href);
    }
  });

  test('a long target is cut in the middle, its start and end kept', () {
    final long =
        'https://bakery.example/${'seasonal/' * 12}menu/autumn-tarts.html';
    final cut = middleCut(long);
    expect(cut.length, 80);
    expect(cut, startsWith('https://bakery.example/'));
    expect(cut, endsWith('autumn-tarts.html'));
    expect(middleCut('out/a.html'), 'out/a.html');
  });

  /// What a click on the one link of [href] in a reply of a chat whose
  /// folder is [folder] (in a worktree of /Users/me/bakery with
  /// [worktree]) did: the path the preview opened, a toast's words, or
  /// the address the browser or the mail app got; '' for nothing.
  Future<String> click(
    WidgetTester tester,
    String href, {
    List<String> found = const [],
    String folder = '/Users/me/bakery',
    bool worktree = false,
    bool inChat = true,
  }) async {
    final outside = <Uri>[];
    final was = openWebOutside;
    openWebOutside = (url) async => outside.add(url);
    addTearDown(() => openWebOutside = was);
    final browser = browserFakes().opened;
    final fake = FakeDaemon([])
      ..answer = (input) => switch (input) {
        FindChatFilesRequest(:final paths) => FindChatFilesResponse(
          found: [
            for (final p in paths)
              if (found.contains(p)) p,
          ],
        ),
        _ => null,
      };
    final d = await fake.connect(tester);
    addTearDown(d.dispose);
    final chat = ChatState('c', folder)
      ..worktree = worktree
          ? Worktree(repo: '/Users/me/bakery', path: folder)
          : null;
    final opened = <String>[];
    final md = AgentMarkdown('[Desktop preview](<$href>)');
    await tester.pumpWidget(
      themed(
        inChat
            ? Previews(
                open: opened.add,
                refusal: (path) => fileLinkRefusal(d, chat, path),
                child: md,
              )
            : md,
      ),
    );
    await tester.tap(
      find.textContaining('Desktop preview', findRichText: true),
    );
    await tester.pumpAndSettle();
    final toast = find.byType(ToastLine);
    return [
      ...opened.map((p) => 'preview $p'),
      if (toast.evaluate().isNotEmpty)
        'toast ${tester.widget<ToastLine>(toast).text}',
      ...[...outside, ...browser].map((u) => 'browser $u'),
    ].join('; ');
  }

  const bakery = '/Users/me/bakery';
  for (final (name, href, found, want) in [
    // The report's case: a preview page the agent made, by its file: URL.
    (
      'a file: URL',
      'file://$bakery/out/desktop.html',
      ['$bakery/out/desktop.html'],
      'preview $bakery/out/desktop.html',
    ),
    (
      'a file: URL with an escaped space',
      'file://$bakery/out/mobile%20preview.png',
      ['$bakery/out/mobile preview.png'],
      'preview $bakery/out/mobile preview.png',
    ),
    (
      'a path with a space, in angle brackets',
      '$bakery/out/menu card.html',
      ['$bakery/out/menu card.html'],
      'preview $bakery/out/menu card.html',
    ),
    (
      'a path relative to the chat’s folder',
      'out/desktop.html',
      ['out/desktop.html'],
      'preview out/desktop.html',
    ),
    (
      'a path with a line',
      'src/oven.dart:12',
      ['src/oven.dart'],
      'preview src/oven.dart',
    ),
    (
      'a file: URL with a line',
      'file://$bakery/src/oven.dart#L12',
      ['$bakery/src/oven.dart'],
      'preview $bakery/src/oven.dart',
    ),
    (
      'a file outside the folder',
      '/tmp/garden/plan.html',
      ['/tmp/garden/plan.html'],
      'preview /tmp/garden/plan.html',
    ),
    (
      'a missing file',
      'out/gone.html',
      <String>[],
      'toast Can’t open “out/gone.html”: no such file.',
    ),
    (
      'a missing file: URL',
      'file://$bakery/out/gone.html',
      <String>[],
      'toast Can’t open “$bakery/out/gone.html”: no such file.',
    ),
    (
      'a file beside the folder',
      '../garden/plan.html',
      ['../garden/plan.html'],
      'preview ../garden/plan.html',
    ),
    (
      'a missing file outside the folder',
      '/tmp/garden/plan.html',
      <String>[],
      'toast Can’t open “/tmp/garden/plan.html”: no such file.',
    ),
    (
      'a scheme Nushi doesn’t open',
      'sandbox:/mnt/data/desktop.png',
      <String>[],
      'toast Can’t open “sandbox:/mnt/data/desktop.png”: Nushi opens only '
          'web, mail and file links.',
    ),
    (
      'an attachment: link',
      'attachment:desktop.png',
      <String>[],
      'toast Can’t open “attachment:desktop.png”: Nushi opens only web, '
          'mail and file links.',
    ),
    (
      'a local dev server',
      'http://localhost:5173/menu',
      <String>[],
      'browser http://localhost:5173/menu',
    ),
    (
      'a site',
      'https://bakery.example/menu',
      <String>[],
      'browser https://bakery.example/menu',
    ),
    (
      'a mail address',
      'mailto:orders@bakery.example',
      <String>[],
      'browser mailto:orders@bakery.example',
    ),
  ]) {
    testWidgets('a click on $name', (tester) async {
      expect(await click(tester, href, found: found), want);
    });
  }

  testWidgets('in a worktree chat, a relative path is its folder’s', (
    tester,
  ) async {
    const wt = '/Users/me/worktrees/bakery-tarts';
    expect(
      await click(
        tester,
        'out/desktop.html',
        found: ['out/desktop.html'],
        folder: wt,
        worktree: true,
      ),
      'preview out/desktop.html',
    );
    expect(
      await click(
        tester,
        'file://$wt/out/gone.html',
        folder: wt,
        worktree: true,
      ),
      'toast Can’t open “$wt/out/gone.html”: no such file.',
    );
  });

  testWidgets('a path from ~ is the home folder’s, on the Mac', (tester) async {
    final home = Platform.environment['HOME']!;
    expect(
      await click(
        tester,
        'file://~/garden/plan%20b.html',
        found: ['$home/garden/plan b.html'],
      ),
      'preview $home/garden/plan b.html',
    );
    expect(
      await click(tester, '~/garden/gone.html'),
      'toast Can’t open “$home/garden/gone.html”: no such file.',
    );
  });

  testWidgets('outside a chat a file link says it opens from its chat', (
    tester,
  ) async {
    expect(
      await click(tester, 'out/desktop.html', inChat: false),
      'toast Can’t open “out/desktop.html” here: a file opens from its chat.',
    );
  });

  testWidgets('with no answer from the daemon, the preview opens and says '
      'its own why', (tester) async {
    final fake = FakeDaemon([])
      ..answer = (input) =>
          input is FindChatFilesRequest ? throw Exception('gone') : null;
    final d = await fake.connect(tester);
    addTearDown(d.dispose);
    expect(
      await fileLinkRefusal(d, ChatState('c', '/Users/me/bakery'), 'a.html'),
      isNull,
    );
  });
}

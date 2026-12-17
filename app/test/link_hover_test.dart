import 'package:flutter/rendering.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/chats/chat_paths.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/main.dart';
import 'package:nushi/markdown/markdown.dart';
import 'package:nushi/preview/preview.dart';
import 'package:nushi/settings/settings.dart';

import 'fake_daemon.dart';
import 'harness.dart';

// The pointer resting on a link in a reply shows where the link goes in
// the app's tooltip, so a link's target is seen before it is clicked.

const _folder = '/Users/me/bakery';
const _long =
    'https://bakery.example/seasonal/autumn/menus/2026/tarts-and-pies/'
    'plum-tart/recipe-card-printable.html';
const _reply =
    'Both pages are ready: '
    '[Desktop preview](file:///Users/me/bakery/out/desktop%20preview.html) '
    'and [the recipe]($_long), with [the plan](sandbox:/mnt/data/plan.md). '
    'Orders go through '
    '[the order form](https://bakery.example@garden.example/order).';

/// The middle of [text] where the reply draws it.
Offset _at(WidgetTester tester, String text) {
  final p = tester.renderObject<RenderParagraph>(
    find.textContaining(text, findRichText: true).first,
  );
  final start = p.text.toPlainText().indexOf(text);
  final box = p
      .getBoxesForSelection(
        TextSelection(baseOffset: start, extentOffset: start + text.length),
      )
      .first
      .toRect();
  return p.localToGlobal(box.center);
}

Future<void> _show(WidgetTester tester, {void Function(String)? selected}) =>
    tester.pumpWidget(
      themed(
        Previews(
          open: (_) {},
          name: (path) => relativeIn(_folder, path),
          child: Padding(
            padding: const EdgeInsets.all(16),
            child: SelectionArea(
              onSelectionChanged: (c) => selected?.call(c?.plainText ?? ''),
              child: const AgentMarkdown(_reply, transcript: true),
            ),
          ),
        ),
      ),
    );

void main() {
  setUpAll(loadFonts);

  testWidgets('a link’s target shows while the pointer rests on it', (
    tester,
  ) async {
    viewport(tester, const Size(720, 300));
    await _show(tester);
    final mouse = await addMouse(tester);

    // A file's, by its path in the chat's folder, its escape read.
    await mouse.moveTo(_at(tester, 'Desktop preview'));
    await tester.pump();
    expect(find.text('out/desktop preview.html'), findsNothing); // the wait
    await tester.pump(const Duration(milliseconds: 500));
    await tester.pumpAndSettle();
    expect(find.text('out/desktop preview.html'), findsOneWidget);
    expect(
      RendererBinding.instance.mouseTracker.debugDeviceActiveCursor(1),
      SystemMouseCursors.click,
    );

    // Off the link: gone.
    await mouse.moveTo(_at(tester, 'Both pages'));
    await tester.pumpAndSettle();
    expect(find.text('out/desktop preview.html'), findsNothing);

    // A long web address: cut in the middle, its host and end kept.
    await mouse.moveTo(_at(tester, 'the recipe'));
    await tester.pump(const Duration(milliseconds: 500));
    await tester.pumpAndSettle();
    final tip = find.textContaining('https://bakery.example/');
    expect(tip, findsOneWidget);
    final words = tester.widget<Text>(tip).textSpan!.toPlainText();
    expect(words, contains('…'));
    expect(words, endsWith('recipe-card-printable.html'));
    expect(words.length, 80);

    // One Nushi can't open still shows where it goes.
    await mouse.moveTo(_at(tester, 'the plan'));
    await tester.pump(const Duration(milliseconds: 500));
    await tester.pumpAndSettle();
    expect(find.text('sandbox:/mnt/data/plan.md'), findsOneWidget);

    // Leaving the reply takes it away.
    await mouse.moveTo(const Offset(700, 290));
    await tester.pumpAndSettle();
    expect(find.text('sandbox:/mnt/data/plan.md'), findsNothing);
  });

  testWidgets('a press takes the tooltip away, and a drag across a link '
      'selects', (tester) async {
    viewport(tester, const Size(720, 300));
    var selected = '';
    await _show(tester, selected: (s) => selected = s);
    final mouse = await addMouse(tester);
    await mouse.moveTo(_at(tester, 'Desktop preview'));
    await tester.pump(const Duration(milliseconds: 500));
    await tester.pumpAndSettle();
    expect(find.text('out/desktop preview.html'), findsOneWidget);

    await mouse.moveTo(_at(tester, 'Both'));
    await mouse.down(_at(tester, 'Both'));
    await tester.pump();
    await mouse.moveTo(_at(tester, 'and'));
    await tester.pump();
    await mouse.up();
    await tester.pumpAndSettle();
    expect(selected, contains('pages are ready: Desktop preview a'));
    expect(find.text('out/desktop preview.html'), findsNothing);
  });

  testWidgets('a scroll takes the tooltip away', (tester) async {
    viewport(tester, const Size(720, 300));
    final scroll = ScrollController();
    addTearDown(scroll.dispose);
    await tester.pumpWidget(
      themed(
        ListView(
          controller: scroll,
          children: const [
            AgentMarkdown(_reply, transcript: true),
            SizedBox(height: 600),
          ],
        ),
      ),
    );
    final mouse = await addMouse(tester);
    await mouse.moveTo(_at(tester, 'Desktop preview'));
    await tester.pump(const Duration(milliseconds: 500));
    await tester.pumpAndSettle();
    final tip = find.text('/Users/me/bakery/out/desktop preview.html');
    expect(tip, findsOneWidget);
    scroll.jumpTo(40);
    await tester.pumpAndSettle();
    expect(tip, findsNothing);
  });

  for (final b in renderThemes) {
    for (final width in [1700.0, 720.0]) {
      renderTest('a reply’s hovered links (${b.name}, ${width.round()})', (
        tester,
      ) async {
        showDetails.value = false;
        final c = chat('c', 'ante', 'Lay out the menu page', folder: _folder);
        final fake = FakeDaemon([c])
          ..chatItems['c'] = [
            Item(
              id: 'u',
              kind: ItemKind.ITEM_KIND_USER_MESSAGE,
              text: 'Make preview pages of the menu, wide and narrow.',
            ),
            Item(id: 'm', kind: ItemKind.ITEM_KIND_AGENT_MESSAGE, text: _reply),
          ];
        final d = await openApp(
          tester,
          fake,
          size: Size(width, 700),
          brightness: b,
        );
        final mouse = await addMouse(tester);
        for (final (link, name) in [
          ('Desktop preview', 'file'),
          ('the recipe', 'web'),
          ('the order form', 'user_name'),
        ]) {
          await mouse.moveTo(_at(tester, link));
          await tester.pump(const Duration(milliseconds: 500));
          await tester.pumpAndSettle();
          await render(
            tester,
            find.byType(NushiApp),
            'link_hover_${name}_${b.name}_${width.round()}',
          );
        }
        await closeView(tester, d);
      }, variant: onMac);
    }
  }

  test('a web address’s tooltip never cuts or hides its host', () {
    // A user name that reads as a host: left out, and said so.
    expect(
      linkTipText('https://bakery.example@garden.example/menu'),
      'https://garden.example/menu\n'
      'A user name before the host is left out.',
    );
    // A long path: the host and port whole, the path cut in the middle.
    final path = '/seasonal/${'autumn/' * 20}plum-tart.html';
    final long = linkTipText('http://bakery.example:5173$path?print=1');
    expect(long, startsWith('http://bakery.example:5173/seasonal/'));
    expect(long, endsWith('plum-tart.html?print=1'));
    expect(long, contains('…'));
    expect(long.length, 80);
    // A long host: whole, however long; only the path gives way.
    final host = '${'menu-' * 30}bakery.example';
    final tip = linkTipText('https://$host/a/${'b' * 60}/tart.html');
    expect(tip, startsWith('https://$host/'));
    expect(tip, endsWith('tart.html'));
    expect(tip.length, 'https://$host'.length + 24);
    // A host past ASCII as Uri has it, its letters escaped, so one that
    // looks like another name can't pass as it; punycode as written.
    expect(
      linkTipText('https://bäkery.example/menu'),
      'https://b%C3%A4kery.example/menu',
    );
    expect(
      linkTipText('https://xn--bkery-dra.example/menu'),
      'https://xn--bkery-dra.example/menu',
    );
    expect(linkTipText('http://[::1]:3000/'), 'http://[::1]:3000/');
  });

  test('a link’s tooltip words for each kind of target', () {
    String tip(String href) =>
        linkTipText(href, name: (path) => relativeIn(_folder, path));
    expect(tip('file:///Users/me/bakery/out/a%20b.html'), 'out/a b.html');
    expect(tip('/Users/me/garden/plan.md:3'), '/Users/me/garden/plan.md');
    expect(tip('out/menu.html#top'), 'out/menu.html');
    expect(tip('https://bakery.example/menu'), 'https://bakery.example/menu');
    expect(tip('mailto:orders@bakery.example'), 'orders@bakery.example');
    expect(tip('attachment:menu.png'), 'attachment:menu.png');
  });
}

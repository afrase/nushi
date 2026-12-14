import 'dart:async';
import 'dart:convert';

import 'package:connectrpc/connect.dart';
import 'package:fixnum/fixnum.dart';
import 'package:flutter/services.dart' show LogicalKeyboardKey;
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/assistant/notes.dart';
import 'package:nushi/assistant/notes_card.dart';
import 'package:nushi/assistant/today_column.dart';
import 'package:nushi/chats/panel_widgets.dart';
import 'package:nushi/controls/skeleton.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/files/files_open.dart' show filesOpen;
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/main.dart';
import 'package:nushi/motion/motion.dart';
import 'package:nushi/settings/settings.dart' show filesTree;
import 'package:nushi/web/web_find.dart' show PageFinder;
import 'package:nushi/web/web_page.dart' show PageHost;

import 'assistant_fixture.dart';
import 'fake_daemon.dart';
import 'fake_web_views.dart';
import 'harness.dart';

// Today's Notes (ADR 0168's amendment of 2026-12-14): the documents the
// assistant wrote in its home's notes/, newest first, each opening in the
// Files pane; listed again as a turn ends and as notes/ changes.

/// Chat c and the assistant on, with its nine notes.
FakeDaemon _fake() =>
    withAssistant(FakeDaemon([chat('c', 'claude', 'Prune the roses')]));

/// The window on Today.
Future<Daemon> _open(
  WidgetTester tester,
  FakeDaemon fake, {
  Size size = const Size(1700, 1000),
  Brightness? brightness,
  bool settle = true,
}) async {
  viewport(tester, size, brightness: brightness);
  final d = await fake.connect(tester);
  d
    ..select('c')
    ..go(const AssistantPlace(AssistantPage.today));
  await tester.pumpWidget(NushiApp(daemon: d));
  if (settle) await tester.pumpAndSettle();
  return d;
}

/// [f] in Today's column.
Finder _inColumn(Finder f) =>
    find.descendant(of: find.byType(TodayColumn), matching: f);

/// The Notes card.
Finder _card() => find.ancestor(
  of: _inColumn(find.text('Notes')),
  matching: find.byType(PanelWidget),
);

/// [f] in the Notes card.
Finder _inCard(Finder f) => find.descendant(of: _card(), matching: f);

/// The top of [text] in the card.
double _top(WidgetTester tester, String text) =>
    tester.getTopLeft(_inCard(find.text(text))).dy;

/// Sends [path]'s next listing, [entries], on its watch.
void _list(FakeDaemon fake, String path, List<FolderEntry> entries) =>
    fake.folderWatches[path]!.add(
      WatchChatFolderResponse(
        folders: [FolderListing(path: path, entries: entries)],
      ),
    );

/// Turn events sent, so each has its own seq.
var _turns = 0;

/// Says the assistant's turn started, then that it ended, as the
/// daemon's next two events of its chat.
Future<void> _turn(WidgetTester tester, FakeDaemon fake) async {
  for (final busy in [true, false]) {
    fake.emit(
      EventsResponse(
        chatId: assistantChatId,
        seq: Int64(1000 + _turns++),
        status: ChatStatus(busy: busy),
      ),
    );
    await tester.pumpAndSettle();
  }
}

void main() {
  setUpAll(loadFonts);

  testWidgets('the newest six, newest first: a title, else the file’s '
      'name, when each changed, and the way to the rest', (tester) async {
    final fake = _fake();
    final d = await _open(tester, fake);
    final names = [
      'Seed order for spring',
      '1:1 with Hazel',
      'Raised beds tracker',
      'rain-gauge.md',
      'compost.csv',
      'Bakery visit: sourdough starter and the rye loaf',
    ];
    for (final (i, name) in names.indexed) {
      expect(_inCard(find.text(name)), findsOne, reason: name);
      if (i > 0) {
        expect(_top(tester, name), greaterThan(_top(tester, names[i - 1])));
      }
    }
    expect(_inCard(find.text('Shed key')), findsNothing);
    expect(_inCard(find.text('20m ago')), findsOne);
    expect(_inCard(find.text('3h ago')), findsOne);
    expect(_inCard(find.text('All 9 in Files')), findsOne);
    expect(fake.notesAsked.map((r) => r.limit).toSet(), {notesShown});
    // Between Last night and MCP servers.
    expect(
      _top(tester, 'Notes'),
      greaterThan(tester.getTopLeft(_inColumn(find.text('Last night'))).dy),
    );
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('each kind its mark: Markdown, a page, another file', (
    tester,
  ) async {
    expect(noteIcon('notes/a.md'), Icons.description_outlined);
    expect(noteIcon('notes/a.html'), Icons.web_outlined);
    expect(noteIcon('notes/a.csv'), Icons.insert_drive_file_outlined);
    expect(noteIcon('notes/plain'), Icons.insert_drive_file_outlined);
    expect(noteKind('notes/a.htm'), 'HTML page');
    expect(noteKind('notes/a.md'), 'Markdown');
    expect(noteKind('notes/a'), 'File');
  });

  testWidgets('a click opens the note in the Files pane beside the chat', (
    tester,
  ) async {
    final d = await _open(tester, _fake());
    await tester.tap(_inCard(find.text('1:1 with Hazel')));
    await tester.pumpAndSettle();
    final chat = d.assistantChat!;
    expect(filesOpen(chat), isTrue);
    expect(chat.files.shown.value?.path, 'notes/1-1-hazel.md');
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('an HTML note opens in the preview’s web view', (tester) async {
    final page = _Page();
    fakeWebViews().newPage = () => page;
    final fake = _fake()
      ..files['notes/garden/beds.html'] = utf8.encode(
        '<!doctype html><title>Raised beds tracker</title><p>Kale</p>',
      );
    final d = await _open(tester, fake);
    await tester.tap(_inCard(find.text('Raised beds tracker')));
    await tester.pumpAndSettle();
    expect(find.byKey(const Key('page')), findsOne);
    expect(page.loads.single, endsWith('notes/garden/beds.html'));
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('All N in Files shows notes/ in the Files tree', (tester) async {
    final d = await _open(tester, _fake());
    await tester.tap(_inCard(find.text('All 9 in Files')));
    await tester.pumpAndSettle();
    expect(filesOpen(d.assistantChat!), isTrue);
    expect(filesTree.value, isTrue);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('six or fewer: no link to the rest', (tester) async {
    final fake = _fake()..notes = assistantNotes().take(2).toList();
    final d = await _open(tester, fake);
    expect(_inCard(find.textContaining('in Files')), findsNothing);
    expect(_inCard(find.text('1:1 with Hazel')), findsOne);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('none yet: the card stays and says where they come from', (
    tester,
  ) async {
    final fake = _fake()..notes = [];
    final d = await _open(tester, fake);
    expect(_inCard(find.text(noNotesYet)), findsOne);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('skeleton rows until listed', (tester) async {
    final fake = _fake();
    final listed = Completer<ListAssistantNotesResponse>();
    fake.on((i) => i is ListAssistantNotesRequest ? listed.future : null);
    final d = await _open(tester, fake, settle: false);
    await tester.pump(Waits.loading * 2);
    expect(_inCard(find.byType(Skeleton)), findsWidgets);
    listed.complete(ListAssistantNotesResponse());
    await tester.pumpAndSettle();
    expect(_inCard(find.byType(Skeleton)), findsNothing);
    expect(_inCard(find.text(noNotesYet)), findsOne);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a failure says so in the card', (tester) async {
    final fake = _fake()
      ..on(
        (i) => i is ListAssistantNotesRequest
            ? Future<ListAssistantNotesResponse>.error(
                ConnectException(Code.failedPrecondition, 'the home is gone'),
              )
            : null,
      );
    final d = await _open(tester, fake);
    expect(
      _inCard(find.text("Can't list the notes: the home is gone")),
      findsOne,
    );
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('listed again as the assistant’s turn ends', (tester) async {
    final fake = _fake()..notes = [];
    final d = await _open(tester, fake);
    expect(_inCard(find.text(noNotesYet)), findsOne);
    fake.notes = assistantNotes().take(1).toList();
    await _turn(tester, fake);
    expect(_inCard(find.text('Seed order for spring')), findsOne);
    expect(_inCard(find.text(noNotesYet)), findsNothing);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('listed again as notes/ changes, not at a watch’s first '
      'listing', (tester) async {
    final fake = _fake();
    final d = await _open(tester, fake);
    final asked = fake.notesAsked.length;
    // The home lists notes/: a listing, and a watch of it.
    _list(fake, '', [FolderEntry(name: notesFolder, kind: 'folder')]);
    await tester.pumpAndSettle();
    expect(fake.notesAsked.length, asked + 1);
    expect(fake.folderWatches[notesFolder], isNotNull);
    // Its first answer, already sent, listed nothing again.
    fake.notes = [
      AssistantNote(
        path: 'notes/tulips.md',
        title: 'Tulips',
        changed: msAgo(Duration.zero),
      ),
      ...assistantNotes(),
    ];
    _list(fake, notesFolder, [FolderEntry(name: 'tulips.md', kind: 'file')]);
    await tester.pumpAndSettle();
    expect(fake.notesAsked.length, asked + 2);
    expect(_inCard(find.text('Tulips')), findsOne);
    expect(_inCard(find.text('All 10 in Files')), findsOne);
    // The same listing again lists nothing again.
    _list(fake, notesFolder, [FolderEntry(name: 'tulips.md', kind: 'file')]);
    await tester.pumpAndSettle();
    expect(fake.notesAsked.length, asked + 2);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('the first note made outside a turn shows', (tester) async {
    final fake = _fake()..notes = [];
    final d = await _open(tester, fake);
    expect(_inCard(find.text(noNotesYet)), findsOne);
    fake.notes = assistantNotes().take(1).toList();
    _list(fake, '', [
      FolderEntry(name: 'MEMORY.md', kind: 'file'),
      FolderEntry(name: notesFolder, kind: 'folder'),
    ]);
    await tester.pumpAndSettle();
    expect(_inCard(find.text('Seed order for spring')), findsOne);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('notes/ removed and made again is watched again', (tester) async {
    final fake = _fake();
    final d = await _open(tester, fake);
    _list(fake, '', [FolderEntry(name: notesFolder, kind: 'folder')]);
    await tester.pumpAndSettle();
    final first = fake.folderWatches[notesFolder];
    fake.notes = [];
    _list(fake, '', [FolderEntry(name: 'MEMORY.md', kind: 'file')]);
    await tester.pumpAndSettle();
    expect(_inCard(find.text(noNotesYet)), findsOne);
    fake.notes = assistantNotes().take(2).toList();
    _list(fake, '', [FolderEntry(name: notesFolder, kind: 'folder')]);
    await tester.pumpAndSettle();
    expect(fake.folderWatches[notesFolder], isNot(same(first)));
    expect(_inCard(find.text('1:1 with Hazel')), findsOne);
    // A notes/ that is a link out is not watched.
    _list(fake, '', [FolderEntry(name: notesFolder, kind: 'link')]);
    await tester.pumpAndSettle();
    final watches = fake.calls
        .whereType<WatchChatFolderRequest>()
        .where((r) => r.path == notesFolder)
        .length;
    _list(fake, '', [FolderEntry(name: notesFolder, kind: 'link')]);
    await tester.pumpAndSettle();
    expect(
      fake.calls
          .whereType<WatchChatFolderRequest>()
          .where((r) => r.path == notesFolder)
          .length,
      watches,
    );
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a row opens from the keyboard', (tester) async {
    final d = await _open(tester, _fake());
    Focus.of(tester.element(_inCard(find.text('1:1 with Hazel'))))
        .requestFocus();
    await tester.pumpAndSettle();
    await tester.sendKeyEvent(LogicalKeyboardKey.enter);
    await tester.pumpAndSettle();
    expect(d.assistantChat!.files.shown.value?.path, 'notes/1-1-hazel.md');
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a failure after a listing keeps the notes and says so', (
    tester,
  ) async {
    var fail = false;
    final fake = _fake()
      ..on(
        (i) => fail && i is ListAssistantNotesRequest
            ? Future<ListAssistantNotesResponse>.error(
                ConnectException(Code.unavailable, 'the daemon went away'),
              )
            : null,
      );
    final d = await _open(tester, fake);
    fail = true;
    await _turn(tester, fake);
    expect(_inCard(find.text('1:1 with Hazel')), findsOne);
    expect(
      _inCard(find.text("Can't list the notes: the daemon went away")),
      findsOne,
    );
    fail = false;
    await _turn(tester, fake);
    expect(_inCard(find.textContaining("Can't list")), findsNothing);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a long title wraps to two lines, then an ellipsis; folded '
      'the card shows the count', (tester) async {
    final fake = _fake()
      ..notes = [
        AssistantNote(
          path: 'notes/long.md',
          title: 'Bakery ' * 40,
          changed: msAgo(const Duration(minutes: 5)),
        ),
      ];
    final d = await _open(tester, fake);
    final title = tester.widget<Text>(_inCard(find.textContaining('Bakery')));
    expect(title.maxLines, 2);
    expect(title.overflow, TextOverflow.ellipsis);
    expect(tester.takeException(), isNull);
    await tester.tap(_inColumn(find.text('Notes')));
    await tester.pumpAndSettle();
    expect(_inCard(find.textContaining('Bakery')), findsNothing);
    expect(_inCard(find.text('1')), findsOne);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('a daemon older than the call: no card, nothing asked', (
    tester,
  ) async {
    final fake = _fake()..api = assistantNotesApi - 1;
    final d = await _open(tester, fake);
    expect(_inColumn(find.text('Notes')), findsNothing);
    expect(fake.notesAsked, isEmpty);
    await closeView(tester, d);
  }, variant: onMac);

  for (final b in Brightness.values) {
    testWidgets('golden of the card, ${b.name}', (tester) async {
      final d = await _open(tester, _fake(), brightness: b);
      await expectLater(
        _card(),
        matchesGoldenFile('goldens/assistant_notes_card_${b.name}.png'),
      );
      await closeView(tester, d);
    }, variant: onMac);
  }

  for (final b in renderThemes) {
    for (final width in [1700.0, 720.0]) {
      renderTest('render, Today with notes at ${width.round()}, ${b.name}', (
        tester,
      ) async {
        final d = await _open(
          tester,
          _fake(),
          size: Size(width, 1000),
          brightness: b,
        );
        await render(
          tester,
          find.byType(NushiApp),
          'assistant_notes_${width.round()}_${b.name}',
        );
        await closeView(tester, d);
      }, variant: onMac);
    }
    renderTest('render, Today with no notes yet, ${b.name}', (tester) async {
      final d = await _open(tester, _fake()..notes = [], brightness: b);
      await render(
        tester,
        find.byType(NushiApp),
        'assistant_notes_none_1700_${b.name}',
      );
      await closeView(tester, d);
    }, variant: onMac);
    for (final (name, file, text) in [
      (
        '1:1 with Hazel',
        'notes/1-1-hazel.md',
        '# 1:1 with Hazel\n\n## 2026-10-29\n\n'
            '- The seed order goes out Friday.\n'
            '- She takes the shed key next week.\n\n'
            '## 2026-10-22\n\n- Moved the compost bins by the fence.\n',
      ),
      (
        'Raised beds tracker',
        'notes/garden/beds.html',
        '<!doctype html><title>Raised beds tracker</title> '
            '<h1>Raised beds</h1><p>Bed 1: kale. Bed 2: beans.</p>',
      ),
    ]) {
      final kind = file.endsWith('.html') ? 'html' : 'md';
      renderTest('render, a $kind note opened from Today, ${b.name}', (
        tester,
      ) async {
        final fake = _fake()..files[file] = utf8.encode(text);
        _tree(fake);
        fakeWebViews().newPage = _Page.new;
        final d = await _open(tester, fake, brightness: b);
        await tester.tap(_inCard(find.text(name)));
        await tester.pumpAndSettle();
        await render(
          tester,
          find.byType(NushiApp),
          'assistant_notes_opened_${kind}_1700_${b.name}',
        );
        await closeView(tester, d);
      }, variant: onMac);
    }
    renderTest('render, Notes listing, ${b.name}', (tester) async {
      final fake = _fake();
      final listed = Completer<ListAssistantNotesResponse>();
      fake.on((i) => i is ListAssistantNotesRequest ? listed.future : null);
      final d = await _open(tester, fake, brightness: b, settle: false);
      await tester.pump(Waits.loading * 2);
      await render(
        tester,
        find.byType(NushiApp),
        'assistant_notes_loading_1700_${b.name}',
      );
      listed.complete(ListAssistantNotesResponse());
      await tester.pumpAndSettle();
      await closeView(tester, d);
    }, variant: onMac);
    renderTest('render, Notes failed, ${b.name}', (tester) async {
      final fake = _fake()
        ..on(
          (i) => i is ListAssistantNotesRequest
              ? Future<ListAssistantNotesResponse>.error(
                  ConnectException(
                    Code.failedPrecondition,
                    "the home's notes/ can't be read",
                  ),
                )
              : null,
        );
      final d = await _open(tester, fake, brightness: b);
      await render(
        tester,
        find.byType(NushiApp),
        'assistant_notes_failed_1700_${b.name}',
      );
      await closeView(tester, d);
    }, variant: onMac);
    renderTest('render, Notes folded, ${b.name}', (tester) async {
      final d = await _open(tester, _fake(), brightness: b);
      await tester.tap(_inColumn(find.text('Notes')));
      await tester.pumpAndSettle();
      await render(
        tester,
        find.byType(NushiApp),
        'assistant_notes_folded_1700_${b.name}',
      );
      await closeView(tester, d);
    }, variant: onMac);
  }
}

/// A page host that draws a plain page and records what it loads.
class _Page implements PageHost {
  final loads = <String>[];

  @override
  Widget view(BuildContext context) => const ColoredBox(
    key: Key('page'),
    color: Color(0xFFFBF7F0),
    child: Center(
      child: Text(
        'The page draws here',
        style: TextStyle(color: Color(0xFF5A4A3A)),
      ),
    ),
  );

  @override
  Future<void> load(String path, String root) async => loads.add(path);

  @override
  Future<void> reload() async {}

  @override
  PageFinder? get finder => null;

  @override
  void dispose() {}
}

/// The home's tree as the Files pane lists it: the memory files and
/// notes/ with its notes, so the pane beside an opened note isn't empty.
void _tree(FakeDaemon fake) {
  final folders = {
    '': [
      FolderEntry(name: 'journal', kind: 'folder'),
      FolderEntry(name: 'memory', kind: 'folder'),
      FolderEntry(name: notesFolder, kind: 'folder'),
      FolderEntry(name: 'MEMORY.md', kind: 'file', size: Int64(900)),
      FolderEntry(name: 'SOUL.md', kind: 'file', size: Int64(300)),
    ],
    notesFolder: [
      FolderEntry(name: 'garden', kind: 'folder'),
      for (final n in assistantNotes())
        if (n.path.split('/') case [_, final name])
          FolderEntry(name: name, kind: 'file', size: Int64(1200)),
    ],
    '$notesFolder/garden': [
      FolderEntry(name: 'beds.html', kind: 'file', size: Int64(2400)),
    ],
  };
  fake.streams = (i) {
    if (i is! WatchChatFolderRequest) return null;
    final entries = folders[i.path];
    if (entries == null) return null;
    final watch = StreamController<WatchChatFolderResponse>()
      ..add(
        WatchChatFolderResponse(
          folders: [FolderListing(path: i.path, entries: entries)],
        ),
      );
    addTearDown(watch.close);
    return watch.stream;
  };
}

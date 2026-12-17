import 'dart:async';
import 'dart:convert';

import 'package:fixnum/fixnum.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/controls/toast.dart';
import 'package:nushi/files/files_pane.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/phone/preview_screen.dart';
import 'package:nushi/settings/settings.dart';

import 'fake_daemon.dart';
import 'harness.dart';

// The report's case, end to end: an agent's reply ends with two links on
// one line to files it made, by their file: URLs. A click opens the file
// where a tool row's would: the Files pane on the Mac, the full-screen
// preview on the phone; a file that isn't there says so.

const _folder = '/Users/me/bakery';
const _desktop = '$_folder/out/desktop preview.md';
const _reply =
    'Both pages are ready: '
    '[Desktop preview](file:///Users/me/bakery/out/desktop%20preview.md) '
    '[Mobile preview](file:///Users/me/bakery/out/mobile.md)';

final Chat _chat = chat('c', 'ante', 'Lay out the menu page', folder: _folder);

/// A daemon with that chat, whose folder has the desktop page only; the
/// files the preview asks for go in [asked].
FakeDaemon _fake(List<String> asked) {
  final open = <StreamController<WatchChatFileResponse>>[];
  addTearDown(() {
    for (final s in open) {
      unawaited(s.close());
    }
  });
  return FakeDaemon([_chat])
    ..answer = ((input) => switch (input) {
      GetChatRequest() => GetChatResponse(
        chat: _chat,
        items: [
          Item(id: 'm', kind: ItemKind.ITEM_KIND_AGENT_MESSAGE, text: _reply),
        ],
      ),
      FindChatFilesRequest(:final paths) => FindChatFilesResponse(
        found: [
          for (final p in paths)
            if (p == _desktop) p,
        ],
      ),
      _ => null,
    })
    ..streams = (input) {
      if (input is! WatchChatFileRequest) return null;
      asked.add(input.path);
      final s = StreamController<WatchChatFileResponse>();
      open.add(s);
      const text = '# The menu, wide\n';
      s.add(
        input.path == _desktop
            ? WatchChatFileResponse(
                path: _desktop,
                data: utf8.encode(text),
                size: Int64(text.length),
              )
            : WatchChatFileResponse(path: input.path, missing: true),
      );
      return s.stream;
    };
}

Future<void> _tapLink(WidgetTester tester, String text) async {
  await tester.tapOnText(find.textRange.ofSubstring(text));
  await tester.pumpAndSettle();
}

String? _toast(WidgetTester tester) {
  final t = find.byType(ToastLine);
  return t.evaluate().isEmpty ? null : tester.widget<ToastLine>(t).text;
}

void main() {
  setUpAll(loadFonts);

  testWidgets('the Mac: a file: link opens the Files pane on the file', (
    tester,
  ) async {
    showDetails.value = false;
    final asked = <String>[];
    final d = await openApp(tester, _fake(asked));
    expect(find.byType(FilesPane), findsNothing);
    await _tapLink(tester, 'Desktop preview');
    expect(find.byType(FilesPane), findsOneWidget);
    expect(d.chats['c']!.files.shown.value?.path, _desktop);
    expect(asked, [_desktop]);
    expect(_toast(tester), isNull);

    await _tapLink(tester, 'Mobile preview');
    expect(
      _toast(tester),
      'Can’t open “$_folder/out/mobile.md”: no such file.',
    );
    expect(d.chats['c']!.files.shown.value?.path, _desktop);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('the phone: a file: link opens its preview full screen', (
    tester,
  ) async {
    final asked = <String>[];
    final phone = await startPhone(tester, _fake(asked), still: true);
    await tester.tap(find.text('Lay out the menu page'));
    await tester.pumpAndSettle();
    await _tapLink(tester, 'Mobile preview');
    expect(
      _toast(tester),
      'Can’t open “$_folder/out/mobile.md”: no such file.',
    );
    expect(find.byType(PreviewScreen), findsNothing);
    await _tapLink(tester, 'Desktop preview');
    expect(find.byType(PreviewScreen), findsOneWidget);
    expect(asked, [_desktop]);
    expect(
      find.textContaining('The menu, wide', findRichText: true),
      findsOneWidget,
    );
    await endPhone(tester, phone);
  }, variant: onPhone);
}

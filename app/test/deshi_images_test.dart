import 'dart:io';
import 'dart:typed_data';

import 'package:crypto/crypto.dart';
import 'package:fixnum/fixnum.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/chats/chat.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/images/chat_images.dart';
import 'package:nushi/images/deshi_images.dart';
import 'package:nushi/images/image_ref.dart';
import 'package:nushi/images/images.dart';
import 'package:nushi/phone/phone_app.dart';
import 'package:nushi/transcript/file_links.dart';
import 'package:nushi/transcript/items.dart';

import 'fake_daemon.dart';
import 'harness.dart';

final Uint8List _png = File('test/goldens/control_fields_dark.png')
    .readAsBytesSync();
final _hash = sha256.convert(_png).toString();
final _name = '${_hash.substring(0, 32)}.png';
final _relative = '\$DESHI_CHAT/img/$_name';
final _absolute = '/garden/sessions/basil/img/$_name';
final _ref = ImageData(
  sha256: _hash,
  size: Int64(_png.length),
  mimeType: 'image/png',
);

/// A saved reply with a tool image either loaded or on an older page.
FakeDaemon _fake(String path, {bool older = false, bool inline = false}) {
  final record = chat('c', 'deshi', 'Seed catalog')..sessionId = 'basil';
  final picture = inline ? ImageData(mimeType: 'image/png', data: _png) : _ref;
  return FakeDaemon([record])
    ..answer = (request) => switch (request) {
      GetChatRequest() => GetChatResponse(
        chat: record,
        older: older ? 4 : 0,
        olderImages: [if (older) picture],
        items: [
          if (!older)
            Item(
              id: 't',
              kind: ItemKind.ITEM_KIND_TOOL_CALL,
              title: 'View image',
              status: 'completed',
              images: [picture],
            ),
          agentSays('a', 'Here are the fields.\n\n![Fields]($path)'),
        ],
      ),
      GetChatImageRequest() => GetChatImageResponse(data: _png),
      _ => null,
    };
}

void main() {
  setUpAll(loadFonts);
  final drawn = find.descendant(
    of: find.byType(LinkedMarkdown),
    matching: find.byType(ClickableImage),
  );
  for (final absolute in [false, true]) {
    final path = absolute ? _absolute : _relative;
    testWidgets('Deshi in a desktop reply, absolute: $absolute', (
      tester,
    ) async {
      final fake = _fake(path, inline: true);
      final d = await fake.connect(tester);
      d.select('c');
      await tester.pumpAndSettle();
      final c = d.selected!;
      await tester.pumpWidget(
        themed(ItemView(c.items.last, c, d, live: false, still: false)),
      );
      await tester.pumpAndSettle();
      expect(tester.widget<ClickableImage>(drawn).image, isA<MemoryImage>());
      expect(fake.calls.whereType<GetChatImageRequest>(), isEmpty);
      await closeView(tester, d);
    }, variant: macAndLinux);

    testWidgets('Deshi on the phone, older page: $absolute', (tester) async {
      final fake = _fake(path, older: absolute);
      final phone = await startPhone(tester, fake, still: true);
      await tester.tap(find.text('Seed catalog'));
      await frames(tester, 8, const Duration(milliseconds: 100));
      await decodeImages(tester);
      expect(drawn, findsOneWidget);
      final request = fake.calls.whereType<GetChatImageRequest>().single;
      expect((request.chatId, request.sha256), ('c', _hash));
      expect(
        find.descendant(
          of: find.byType(LinkedMarkdown),
          matching: find.byType(ImageRef),
        ),
        findsOneWidget,
      );
      await render(tester, find.byType(PhoneApp), 'deshi_inline_$absolute');
      await endPhone(tester, phone);
    });
  }

  test('only an image in the current chat can supply a reference', () {
    final refs = (
      images: ChatImages((_, _) => throw StateError('unexpected fetch')),
      chatId: 'c',
    );
    for (final path in [
      '/garden/sessions/mint/img/$_name',
      'https://example.test$_absolute',
      'file://host$_absolute',
      '$_relative?other',
      '$_relative#other',
      '\$OTHER/img/$_name',
      '\$DESHI_CHAT/img/${'a' * 32}.png',
      '\$DESHI_CHAT/img/$_name.txt',
    ]) {
      expect(
        deshiImage(Uri.parse(path), 'basil', [], [_ref], refs),
        isNull,
        reason: path,
      );
    }
    expect(deshiImage(Uri.parse(_relative), 'basil', [], [], refs), isNull);
  });

  test('trimming keeps only references, letting go forgets them', () {
    final c = ChatState('c', '/garden')
      ..agent = 'deshi'
      ..load(
        GetChatResponse(
          items: [
            userSays('u', 'Fields')
              ..images.add(ImageData(data: _png, mimeType: 'image/png')),
            agentSays('a', '![Fields]($_relative)'),
          ],
        ),
      );
    addTearDown(c.dispose);
    expect(c.trim(1), isTrue);
    expect(c.olderImages.single.sha256, _hash);
    expect(c.olderImages.single.data, isEmpty);
    c.letGo();
    expect(c.olderImages, isEmpty);
  });
}

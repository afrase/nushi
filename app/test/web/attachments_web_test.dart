@TestOn('browser')
library;

import 'dart:typed_data';
import 'dart:ui' as ui;

import 'package:file_selector/file_selector.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/chats/chat.dart';
import 'package:nushi/composer/attached_files.dart';
import 'package:nushi/images/images.dart';
import 'package:web/web.dart' as web;

/// A screenshot as the phone's picker or paste handler gives it to the draft.
Future<Uint8List> _attach(ChatState chat, int width, int height) async {
  final recorder = ui.PictureRecorder();
  ui.Canvas(recorder).drawColor(const ui.Color(0xff406080), ui.BlendMode.src);
  final picture = recorder.endRecording();
  final image = await picture.toImage(width, height);
  picture.dispose();
  final png = await image.toByteData(format: ui.ImageByteFormat.png);
  image.dispose();
  final bytes = png!.buffer.asUint8List();
  final file = XFile.fromData(bytes, name: 'screen.png', mimeType: 'image/png');
  addTearDown(() => web.URL.revokeObjectURL(file.path));
  expect(await attachFiles(chat, [file]), isEmpty);
  return bytes;
}

void main() {
  test('a phone screenshot goes as an image, not a file upload', () async {
    final chat = ChatState('c', '/garden')..canImages = true;
    addTearDown(chat.dispose);
    final bytes = await _attach(chat, 40, 30);
    expect(chat.draft.files.value, isEmpty);
    final image = chat.draft.images.value.single;
    expect(image.mimeType, 'image/png');
    expect(image.data, bytes);
  });

  test('a tall screenshot scales to fit and keeps its shape', () async {
    final chat = ChatState('c', '/garden')..canImages = true;
    addTearDown(chat.dispose);
    await _attach(chat, 500, maxImageSide * 2);
    expect(chat.draft.files.value, isEmpty);
    final data = chat.draft.images.value.single.data;
    final codec = await ui.instantiateImageCodec(Uint8List.fromList(data));
    addTearDown(codec.dispose);
    final frame = await codec.getNextFrame();
    addTearDown(frame.image.dispose);
    expect((frame.image.width, frame.image.height), (250, maxImageSide));
  });

  test('an agent without image support still gets a file', () async {
    final chat = ChatState('c', '/garden');
    addTearDown(chat.dispose);
    final bytes = await _attach(chat, 40, 30);
    expect(chat.draft.images.value, isEmpty);
    expect(chat.draft.files.value.single.data, bytes);
  });
}

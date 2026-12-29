import 'dart:io';

import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/projects/project_tile.dart';
import 'package:nushi/projects/tile_mark.dart';

import 'fake_daemon.dart';
import 'tile_mark_test.dart' show tileOffset;

const _emojiFont = '/System/Library/Fonts/Apple Color Emoji.ttc';

void main() {
  setUpAll(loadFonts);
  setUp(() => centreMarksByInk = true);
  for (final size in [ProjectTile.large, ProjectTile.small]) {
    testWidgets(
      'an emoji is in the middle of a tile of ${size.toInt()}',
      (tester) async {
        final font = FontLoader('Apple Color Emoji')
          ..addFont(
            Future.syncValue(
              ByteData.sublistView(File(_emojiFont).readAsBytesSync()),
            ),
          );
        await tester.runAsync(font.load);
        for (final mark in ['😄', '🦊', '🌱', '😄x']) {
          final off = await tileOffset(tester, mark, size);
          expect(off.dx.abs(), lessThanOrEqualTo(0.5), reason: '$mark, across');
          expect(off.dy.abs(), lessThanOrEqualTo(0.5), reason: '$mark, down');
        }
      },
      // Only where the Mac's emoji font is to be read: not Linux, nor a
      // Mac that keeps it elsewhere.
      skip: !File(_emojiFont).existsSync(),
    );
  }
}

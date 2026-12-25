import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/images/images.dart';
import 'package:nushi/images/svg_image.dart';
import 'package:nushi/markdown/markdown.dart';
import 'package:nushi/preview/preview.dart';

import 'fake_daemon.dart';
import 'harness.dart';

// An image in an agent's reply is found as a link to the same file is: a
// path relative to the chat's folder showed only as its words, with no why.
void main() {
  setUpAll(loadFonts);

  late Directory dir;
  late String folder;
  setUp(() {
    dir = tempDir('chat-images');
    folder = '${dir.path}/bakery';
    final png = File('test/goldens/control_fields_dark.png').readAsBytesSync();
    for (final p in ['bakery/out/menu.png', 'bakery/out/tart card.png']) {
      File('${dir.path}/$p')
        ..createSync(recursive: true)
        ..writeAsBytesSync(png);
    }
    File('${dir.path}/garden.png').writeAsBytesSync(png);
    File('$folder/out/oven.svg').writeAsStringSync(
      '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 8 8"/>',
    );
  });

  /// What [markdown]'s one image shows as in a chat in [at] (null: outside
  /// a chat): the path of the file drawn, 'svg', or its words.
  Future<String> shown(
    WidgetTester tester,
    String markdown, {
    String? at,
  }) async {
    final md = AgentMarkdown(markdown);
    final drawn = find.byType(ClickableImage);
    final svg = find.byType(SvgImage);
    final words = find.textContaining('[image:');
    await tester.pumpWidget(const SizedBox()); // the last one's gone
    await tester.runAsync(() async {
      await tester.pumpWidget(
        themed(at == null ? md : Previews(open: null, folder: at, child: md)),
      );
      // Until the file was looked at, however long that takes.
      while ([drawn, svg, words].every((f) => f.evaluate().isEmpty)) {
        await Future<void>.delayed(const Duration(milliseconds: 5));
        await tester.pump();
      }
    });
    if (svg.evaluate().isNotEmpty) return 'svg';
    if (drawn.evaluate().isEmpty) return tester.widget<Text>(words).data!;
    final image = tester.widget<ClickableImage>(drawn).image;
    return (image as FileImage).file.path;
  }

  testWidgets('a path from the chat’s folder is the file there', (
    tester,
  ) async {
    for (final (written, file) in [
      ('out/menu.png', 'out/menu.png'),
      ('./out/menu.png', 'out/menu.png'),
      ('out/tart%20card.png', 'out/tart card.png'),
      ('<out/tart card.png>', 'out/tart card.png'),
      ('../garden.png', '../garden.png'),
    ]) {
      expect(
        await shown(tester, '![Menu]($written)', at: folder),
        '$folder/$file',
        reason: written,
      );
    }
    expect(
      await shown(tester, '<img src="out/menu.png" alt="Menu">', at: folder),
      '$folder/out/menu.png',
    );
    expect(await shown(tester, '![Oven](out/oven.svg)', at: folder), 'svg');
  });

  testWidgets('a whole path shows as before, in a chat or not', (tester) async {
    final path = '$folder/out/menu.png';
    for (final written in [path, 'file://$path']) {
      expect(await shown(tester, '![Menu]($written)', at: folder), path);
      expect(await shown(tester, '![Menu]($written)'), path);
    }
  });

  testWidgets('one that can’t show says why', (tester) async {
    for (final (written, why) in [
      ('out/gone.png', 'no such file: out/gone.png'),
      ('out', 'not a file: out'),
      ('~/no-such-garden.png', 'no such file: ~/no-such-garden.png'),
      (
        'sandbox:/mnt/data/menu.png',
        'not a web or file address: sandbox:/mnt/data/menu.png',
      ),
      // Another machine's share, however it's spelled, is never looked at:
      // on Windows a look signs in to it.
      ('//garden.example/a.png', 'not a file on this computer'),
      ('%2F%2Fgarden.example%2Fa.png', 'not a file on this computer'),
      ('%5C%5Cgarden.example%5Ca.png', 'not a file on this computer'),
      ('/%5Cgarden.example/a.png', 'not a file on this computer'),
      ('file:////garden.example/a.png', 'not a file on this computer'),
    ]) {
      expect(
        await shown(tester, '![Menu]($written)', at: folder),
        '[image: Menu ($why)]',
        reason: written,
      );
    }
    expect(
      await shown(tester, '![Menu](out/menu.png)'),
      '[image: Menu (a file shows only in its chat)]',
    );
  });
}

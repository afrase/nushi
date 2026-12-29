import 'dart:io';

import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/theme/theme.dart';

/// A Japanese font and the emoji font from the Mac, loaded once and set
/// as the box's text's fallback, so a render draws `日本語 🎉` rather than
/// empty boxes (a test has no system fallback). Nothing where the Mac's
/// fonts aren't there.
Future<void> renderFonts(WidgetTester tester) async {
  const fonts = {
    'Render CJK': '/System/Library/Fonts/Hiragino Sans GB.ttc',
    'Apple Color Emoji': '/System/Library/Fonts/Apple Color Emoji.ttc',
  };
  if (!_fontsLoaded) {
    for (final MapEntry(key: family, value: path) in fonts.entries) {
      final file = File(path);
      if (!file.existsSync()) return;
      final loader = FontLoader(family)
        ..addFont(
          Future.syncValue(ByteData.sublistView(file.readAsBytesSync())),
        );
      await tester.runAsync(loader.load);
    }
    _fontsLoaded = true;
  }
  NushiTheme.debugUiFallback = fonts.keys.toList();
}

bool _fontsLoaded = false;

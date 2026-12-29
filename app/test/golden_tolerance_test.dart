import 'dart:ffi' show Abi;
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';

import 'flutter_test_config.dart';
import 'golden_tolerance.dart';
import 'harness.dart' show tempDir;

// Which goldens each set compares, and how far Mac CI can differ.

void main() {
  final key = Uri.parse('goldens/sample.png');
  final dark = File('test/goldens/control_fields_dark.png').readAsBytesSync();
  LocalFileComparator local() =>
      LocalFileComparator(tempDir('goldens-').uri.resolve('sample_test.dart'));

  test('a regular Linux shard rejects a missed golden on any host', () {
    final shard = comparatorForSet('linux', local());
    expect(() => shard.compare(dark, key), throwsFlutterError);
    expect(() => shard.update(key, dark), throwsFlutterError);
  });

  if (Abi.current() == Abi.linuxX64) {
    test('Linux compares and updates only its own baseline', () async {
      final mac = local();
      final light = File('test/goldens/control_fields_light.png')
          .readAsBytesSync();
      await mac.update(key, dark);
      final linux = comparatorForSet('linux-goldens', mac);
      // Even a matching Mac image cannot stand in for a missing Linux one.
      await expectLater(linux.compare(dark, key), throwsA(isA<TestFailure>()));
      await linux.update(key, light);
      final file = File.fromUri(
        mac.basedir.resolve('goldens/linux/sample.png'),
      );
      expect(file.readAsBytesSync(), light);
      expect(await linux.compare(light, key), isTrue);
      await expectLater(linux.compare(dark, key), throwsFlutterError);
      expect(await mac.compare(dark, key), isTrue);
    });
  } else {
    test('linux-goldens fails on the wrong host instead of skipping', () {
      expect(
        () => comparatorForSet('linux-goldens', local()),
        throwsFlutterError,
      );
    });
  }

  test('a small golden passes a few pixels of text drawn apart', () {
    // The restart banner, 5,500 pixels: 57 differed on CI (1.03%).
    expect(goldenWithin(57, 5500), isTrue);
    expect(goldenWithin(goldenFewPixels, 5500), isTrue);
    expect(goldenWithin(goldenFewPixels + 1, 5500), isFalse);
  });

  test('a mid-sized one, up to 1%', () {
    expect(goldenWithin(1000, 120000), isTrue);
    expect(goldenWithin(1300, 120000), isFalse);
  });

  test('a whole window, no more than the cap however large', () {
    const window = 1700 * 900; // 1% is 15,300
    expect(goldenWithin(goldenMostPixels, window), isTrue);
    expect(goldenWithin(goldenMostPixels + 1, window), isFalse);
  });

  test('a PNG’s pixels from its header', () {
    expect(pngPixels(dark), 600 * 152);
  });
}

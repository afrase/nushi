import 'dart:io';

import 'package:test/test.dart';

import '../../tool/gen_core_web.dart' show coreTests;

void main() {
  // core_web.dart is written by hand-run tool/gen_core_web.dart: a core
  // test added without running it again would never run in Chrome.
  test('core_web.dart runs every core test, each once', () {
    final source = File('test/core_web.dart').readAsStringSync();
    final imported = [
      for (final m in RegExp(
        r"^import '(core/[^']+)' as t\d+;",
        multiLine: true,
      ).allMatches(source))
        m[1]!,
    ];
    final grouped = [
      for (final m in RegExp(r"group\(\s*'(core/[^']+)'").allMatches(source))
        m[1]!,
    ];
    final tests = coreTests();
    expect(tests, isNotEmpty);
    expect(imported, tests);
    expect(grouped, tests);
  });
}

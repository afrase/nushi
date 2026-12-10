import 'package:flutter_test/flutter_test.dart';

/// Whether a finder found something in any frame drawn since it was
/// made ([everShown]), until [dispose]: what came and went between two
/// pumps (a spinner shown for a blink) is caught too.
class EverShown {
  new _(this._finder);

  final Finder _finder;
  bool _watching = true;

  /// Whether a frame has had it.
  bool get value => _value;
  bool _value = false;

  /// Watches no more.
  void dispose() => _watching = false;
}

/// Watches every frame from now on for [finder] ([EverShown]).
EverShown everShown(WidgetTester tester, Finder finder) {
  final watch = EverShown._(finder);
  tester.binding.addPersistentFrameCallback((_) {
    if (watch._watching && watch._finder.evaluate().isNotEmpty) {
      watch._value = true;
    }
  });
  return watch;
}

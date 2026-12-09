import 'dart:async';

import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/controls/freshness.dart';
import 'package:nushi/motion/motion.dart';

import 'harness.dart';

void main() {
  final minutesAgo = fixtureNow.subtract(const Duration(minutes: 3));

  test('an answer is current: a list says nothing, a page says when; '
      'asked again, a list says only that', () {
    final f = Freshness(() {})..ok();
    expect(f.okAt, fixtureNow);
    expect(f.line(), isNull);
    expect(f.line(always: true), 'Updated just now');
    // Asked again: the list says it's refreshing, not "Loading…" over it.
    f.asking = true;
    expect(f.line(), 'Refreshing…');
    expect(f.line(always: true), 'Updated just now, refreshing');
    expect(Freshness(() {}).line(), isNull);
    expect((Freshness(() {})..asking = true).line(), 'Loading…');
  });

  test('a copy kept from before says when it was read, until an answer', () {
    final f = Freshness(() {})..keptAt = minutesAgo;
    expect(f.line(), 'Updated 3m ago');
    f.asking = true;
    expect(f.line(), 'Updated 3m ago, refreshing');
    f
      ..asking = false
      ..ok();
    expect(f.keptAt, isNull);
    expect(f.line(), isNull);
  });

  test('a failed ask is said once something shows, as of when it was read', () {
    final f = Freshness(() {})..lastFailed = true;
    expect(f.failed, isFalse); // nothing shows: the holder says the error
    expect(f.line(), isNull);
    // The copy comes after the failure (Jira's cache read losing the race):
    // the failure stays, as of the copy's time.
    f.keptAt = minutesAgo;
    expect(f.failed, isTrue);
    expect(f.line(), "Couldn't refresh, as of 3m ago");

    final answered = Freshness(() {})
      ..ok(minutesAgo)
      ..lastFailed = true;
    expect(answered.keptAt, isNull); // no copy: the last answer shows
    expect(answered.line(), "Couldn't refresh, as of 3m ago");
    answered.ok();
    expect(answered.failed, isFalse);
    expect(answered.line(), isNull);
  });

  test('clear forgets the thing before', () {
    final f = Freshness(() {})
      ..ok(minutesAgo)
      ..keptAt = minutesAgo
      ..lastFailed = true
      ..clear();
    expect((f.okAt, f.keptAt, f.failed), (null, null, false));
  });

  testWidgets('a Refresh holds Waits.refreshShown at least, and until its '
      'ask ends; a press meanwhile asks nothing', (tester) async {
    var redrawn = 0;
    var asked = 0;
    final f = Freshness(() => redrawn++)..ok(minutesAgo);
    var answer = Completer<void>();
    Future<void> ask() {
      asked++;
      return answer.future;
    }

    var done = false;
    final first = f.refreshAsked(ask);
    unawaited(first.then((_) => done = true));
    expect((asked, f.holding, f.busy, redrawn), (1, true, true, 1));
    expect(f.line(always: true), 'Updated 3m ago, refreshing');
    await tester.pump(Waits.refreshShown ~/ 2);
    expect(f.refreshAsked(ask), same(first));
    expect(asked, 1);
    answer.complete(); // an instant answer: the hold still runs
    await tester.pump();
    expect((f.holding, done), (true, false));
    await tester.pump(Waits.refreshShown ~/ 2);
    expect((f.holding, done, redrawn), (false, true, 2));

    // A slow answer: held until it comes.
    answer = Completer();
    done = false;
    unawaited(f.refreshAsked(ask).then((_) => done = true));
    await tester.pump(Waits.refreshShown * 3);
    expect((asked, f.holding, done), (2, true, false));
    answer.complete();
    await tester.pump();
    expect((f.holding, done), (false, true));
  });

  testWidgets('a hold ended early (the view went, another thing shows) '
      'ends its Future, and the next Refresh asks again', (tester) async {
    var redrawn = 0;
    var asked = 0;
    final f = Freshness(() => redrawn++);
    final never = Completer<void>();
    Future<void> ask() {
      asked++;
      return never.future;
    }

    var done = false;
    unawaited(f.refreshAsked(ask).then((_) => done = true));
    f.endHold();
    await tester.pump();
    expect((f.holding, done, redrawn), (false, true, 1));
    unawaited(f.refreshAsked(ask));
    expect((asked, f.holding), (2, true));
    f.clear();
    expect(f.holding, isFalse);
    await tester.pump(Waits.refreshShown);
    expect(f.holding, isFalse);
  });

  testWidgets('a hold ended early leaves nothing waiting: its ask ending '
      "later redraws nothing and ends no later Refresh's hold", (tester) async {
    var redrawn = 0;
    final f = Freshness(() => redrawn++);
    final first = Completer<void>();
    unawaited(f.refreshAsked(() => first.future));
    f.endHold(); // the view went within Waits.refreshShown
    await tester.pump(Waits.refreshShown);
    first.complete(); // the ask it held ends after all
    await tester.pump();
    expect((f.holding, redrawn), (false, 1));

    final second = Completer<void>();
    var done = false;
    unawaited(f.refreshAsked(() => second.future).then((_) => done = true));
    final third = Completer<void>();
    f.endHold();
    unawaited(f.refreshAsked(() => third.future));
    second.complete(); // the ended hold's ask: the new hold stays
    await tester.pump(Waits.refreshShown);
    expect((done, f.holding), (true, true));
    third.complete();
    await tester.pump();
    expect(f.holding, isFalse);
  });
}

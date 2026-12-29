// The phone's Link when a ping's answer is late (link.dart): behind a large
// upload on a slow uplink the channel still moves bytes, and isn't dropped;
// a silent one is, after Link.answer.
import 'dart:async';

import 'package:daemon_transport/remote_transport.dart' show Unreachable;
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/phone/connection_bar.dart';
import 'package:nushi/phone/link.dart';
import 'package:nushi/phone/phone.dart';
import 'package:nushi/phone/phone_app.dart';
import 'package:nushi/phone/platform.dart';

import 'fake_daemon.dart';
import 'harness.dart';

/// A Link on a live channel whose pings [answer] answers, its bytes moved
/// read from [moved], counting its resets.
(Link, Daemon, List<int>) _link(
  Completer<PingResponse> answer,
  int Function() moved,
) {
  final fake = FakeDaemon([])
    ..answer = (input) => input is PingRequest ? answer.future : null;
  final d = Daemon(transport: fake, remote: true);
  final resets = <int>[];
  final link = Link(
    d,
    reset: () async => resets.add(1),
    live: () => true,
    moved: moved,
  );
  return (link, d, resets);
}

void main() {
  setUpAll(loadFonts);
  const slow = 'Slow to connect. Still trying…';

  testWidgets('a slow retry explains the wait without blaming the relay', (
    tester,
  ) async {
    final fake = FakeDaemon([]);
    final phone = await startPhone(tester, fake, still: true);
    fake.down = true;
    await phone.link!.check();
    final answer = Completer<PingResponse>();
    fake
      ..down = false
      ..answer = (input) => input is PingRequest ? answer.future : null;
    await tester.pump(const Duration(seconds: 1)); // automatic retry
    await tester.pump(const Duration(seconds: 3));
    expect(find.text('Reconnecting…'), findsOneWidget);
    await tester.pump(const Duration(seconds: 1));
    expect(find.text(slow), findsOneWidget);
    expect(find.text('Reconnecting…'), findsNothing);
    expect(find.textContaining('relay'), findsNothing);
    await render(tester, find.byType(PhoneApp), 'phone_slow_retry');

    // Waiting longer than a silent live channel allows is fine on a dial.
    await tester.pump(Link.answer);
    expect(find.text(slow), findsOneWidget);
    expect(phone.link!.failures, 1);
    answer.complete(PingResponse(apiVersion: apiVersion));
    await frames(tester, 2);
    expect(phone.daemon!.connected, isTrue);
    expect(find.text(slow), findsNothing);
    await endPhone(tester, phone);
  });

  testWidgets('a delay neither retries early nor hides a timeout', (
    tester,
  ) async {
    var calls = 0;
    final answer = Completer<PingResponse>();
    final fake = FakeDaemon([])
      ..answer = (input) {
        if (input is! PingRequest) return null;
        calls++;
        return answer.future;
      };
    final phone = await startPhone(tester, fake, still: true);
    expect(find.text('Connecting…'), findsOneWidget);
    await tester.pump(Link.dial - const Duration(seconds: 1));
    expect(calls, 1);
    expect(find.text(slow), findsOneWidget);
    await tester.pump(const Duration(seconds: 1));
    expect(phone.link!.why, Unreachable.timeout);
    expect(find.text(slow), findsNothing);

    // After two timeouts the warning stays, even on another slow try.
    await tester.pump(const Duration(seconds: 1) + Link.dial);
    expect(find.text('Try again'), findsOneWidget);
    await tester.pump(const Duration(seconds: 2) + Link.answer);
    expect(calls, 3);
    expect(find.textContaining('connection timed out'), findsOneWidget);
    expect(find.text(slow), findsNothing);
    answer.complete(PingResponse(apiVersion: apiVersion));
    await frames(tester, 2);
    expect(find.textContaining('connection timed out'), findsNothing);
    await endPhone(tester, phone);
  });

  // A queued upload at 512 kbit/s and at 100 kbit/s. The second takes
  // longer than even a fresh dial allows.
  for (final (rate, seconds) in [(64000, 20), (12500, 80)]) {
    testWidgets('a ping behind a $seconds s upload keeps the channel', (
      tester,
    ) async {
      final answer = Completer<PingResponse>();
      var moved = 0;
      final (link, d, resets) = _link(answer, () => moved);
      final ping = link.check();
      for (var s = 0; s < seconds; s++) {
        moved += rate;
        await tester.pump(const Duration(seconds: 1));
      }
      expect(resets, isEmpty);
      answer.complete(PingResponse(apiVersion: apiVersion));
      await tester.pump();
      expect(await ping, isTrue);
      expect(d.connected, isTrue);
      link.dispose();
      d.dispose();
    });
  }

  testWidgets('a late reply shows progress only while data moves', (
    tester,
  ) async {
    final answer = Completer<PingResponse>();
    var moved = 0;
    final (link, d, resets) = _link(answer, () => moved);
    d.connected = true; // the last ping succeeded
    final phone = Phone(PhonePlatform())
      ..daemon = d
      ..link = link;
    viewport(tester, const Size(320, 568), ratio: 2);
    final bar = find.byType(ConnectionBar);
    await tester.pumpWidget(themed(ConnectionBar(phone), still: true));
    final ping = link.check();
    moved += 1024;
    const progress = 'Slow connection. Data is still moving.';
    await tester.pump(Link.answer - const Duration(seconds: 1));
    expect(find.text(progress), findsNothing);
    await tester.pump(const Duration(seconds: 1));
    expect(find.text(progress), findsOneWidget);
    expect(find.text('Reconnecting…'), findsNothing);
    expect(d.connected, isTrue);
    expectTextInside(tester, 320);
    expectWordsWhole(tester, bar);
    await render(tester, bar, 'phone_slow_transfer');

    await tester.pump(Link.answer); // one quiet interval
    expect(find.text(progress), findsNothing);
    expect(find.text('Waiting for your Mac…'), findsOneWidget);
    moved += 4096;
    await tester.pump(Link.answer);
    expect(find.text(progress), findsOneWidget);
    answer.complete(PingResponse(apiVersion: apiVersion));
    await frames(tester, 2);
    expect(await ping, isTrue);
    expect(resets, isEmpty);
    expect(find.text(progress), findsNothing);
    await endPhone(tester, phone);
  });

  testWidgets('even a moving channel must eventually answer', (tester) async {
    final answer = Completer<PingResponse>();
    var moved = 0;
    final (link, d, resets) = _link(answer, () => moved);
    final ping = link.check();
    for (var t = Duration.zero; t < Link.transfer; t += Link.answer) {
      moved += 16000;
      await tester.pump(Link.answer);
    }
    expect(resets, isNotEmpty);
    expect(await ping, isFalse);
    expect(link.why, Unreachable.timeout);
    link.dispose();
    d.dispose();
  });

  // The ping alone moves bytes. Don't mistake it for a transfer.
  for (final (bytes, quiet, status) in [
    (100, 1, LinkDelay.waiting),
    (16000, 2, LinkDelay.transferring),
  ]) {
    testWidgets('after $bytes bytes, $quiet quiet checks end the wait', (
      tester,
    ) async {
      final answer = Completer<PingResponse>();
      var moved = 0;
      final (link, d, resets) = _link(answer, () => moved);
      final ping = link.check();
      moved += bytes;
      await tester.pump(Link.answer);
      expect(link.delay, status);
      for (var i = 0; i < quiet; i++) {
        expect(resets, isEmpty);
        await tester.pump(Link.answer);
      }
      expect(resets, isNotEmpty);
      answer.completeError(StateError('connection lost'));
      await tester.pump();
      expect(await ping, isFalse);
      expect(link.delay, isNull);
      link.dispose();
      d.dispose();
    });
  }

  testWidgets('a silent channel is dropped after Link.answer', (tester) async {
    final answer = Completer<PingResponse>();
    final (link, d, resets) = _link(answer, () => 5);
    bool? ok;
    unawaited(link.check().then((v) => ok = v));
    await tester.pump(Link.answer - const Duration(seconds: 1));
    expect(resets, isEmpty);
    await tester.pump(const Duration(seconds: 1));
    expect(resets, isNotEmpty);
    // The reset ends the ping on a real channel; here its answer fails.
    answer.completeError(StateError('connection lost'));
    await tester.pump();
    await tester.pump();
    expect(ok, isFalse);
    expect(link.failures, 1);
    link.dispose();
    d.dispose();
  });
}

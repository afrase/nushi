// The phone's Link when a ping's answer is late (link.dart): behind a large
// upload on a slow uplink the channel still moves bytes, and isn't dropped;
// a silent one is, after Link.answer.
import 'dart:async';

import 'package:daemon_transport/remote_transport.dart' show Unreachable;
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/phone/link.dart';

import 'fake_daemon.dart';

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

  testWidgets('a transfer can pause for one check and carry on', (
    tester,
  ) async {
    final answer = Completer<PingResponse>();
    var moved = 0;
    final (link, d, resets) = _link(answer, () => moved);
    final ping = link.check();
    moved += 16000;
    await tester.pump(Link.answer);
    await tester.pump(Link.answer); // one quiet interval
    moved += 16000;
    await tester.pump(Link.answer);
    answer.complete(PingResponse(apiVersion: apiVersion));
    await tester.pump();
    expect(await ping, isTrue);
    expect(resets, isEmpty);
    link.dispose();
    d.dispose();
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

  for (final (bytes, quiet) in [(100, 1), (16000, 2)]) {
    testWidgets('after $bytes bytes, $quiet quiet checks end the wait', (
      tester,
    ) async {
      final answer = Completer<PingResponse>();
      var moved = 0;
      final (link, d, resets) = _link(answer, () => moved);
      final ping = link.check();
      moved += bytes;
      await tester.pump(Link.answer);
      for (var i = 0; i < quiet; i++) {
        expect(resets, isEmpty);
        await tester.pump(Link.answer);
      }
      expect(resets, isNotEmpty);
      answer.completeError(StateError('connection lost'));
      await tester.pump();
      expect(await ping, isFalse);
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

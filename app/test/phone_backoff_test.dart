import 'package:connectrpc/connect.dart' as connect;
import 'package:daemon_transport/remote_transport.dart' show Unreachable;
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/phone/link.dart';

import 'fake_daemon.dart';
import 'harness.dart';

// The phone's link to a Mac that doesn't answer (ADR 0054): tried again
// after 1 s, then twice as long each time up to 30 s, never while the
// page is hidden (iOS freezes it), and at once when it shows again.

void main() {
  testWidgets('a Mac that doesn’t answer is tried after 1, 2, 4, 8, 16, '
      '30 and 30 s; none while hidden; at once when shown', (tester) async {
    final fake = FakeDaemon([])..down = true;
    final d = Daemon(transport: fake, remote: true);
    var tries = 0;
    final link = Link(d, reset: () async {}, live: () => false);
    link
      ..addListener(() {
        if (link.trying) tries++; // a try starting
      })
      ..start();
    await tester.pump();
    expect(tries, 1);

    /// The next try comes [gap] after the last, not before.
    Future<void> nextAfter(Duration gap) async {
      final was = tries;
      await tester.pump(gap - const Duration(milliseconds: 1));
      expect(tries, was, reason: 'tried before $gap');
      await tester.pump(const Duration(milliseconds: 1));
      expect(tries, was + 1, reason: 'not tried after $gap');
    }

    for (final s in [1, 2, 4, 8, 16, 30, 30]) {
      await nextAfter(Duration(seconds: s));
    }
    expect(link.failures, 8);

    link
      ..visible(shown: false)
      ..online(); // no need to dial in the background, even on a new network
    await tester.pump(const Duration(seconds: 60));
    expect(tries, 8);
    link.visible(shown: true);
    await tester.pump();
    expect(tries, 9);
    // Counting again from the first wait: what failed while hidden
    // doesn't count.
    await nextAfter(const Duration(seconds: 1));

    link.dispose();
    d.dispose();
    await tester.pump(const Duration(minutes: 1));
  });

  testWidgets('a brief loss of the relay stays quiet, a lasting one shows', (
    tester,
  ) async {
    Unreachable? failure;
    final fake = FakeDaemon([])
      ..answer = (input) {
        if (input is PingRequest && failure != null) {
          throw connect.ConnectException(
            connect.Code.unavailable,
            'daemon unavailable',
            cause: failure,
          );
        }
        return null;
      };
    final phone = await startPhone(tester, fake, still: true);
    final link = phone.link!;
    failure = Unreachable.relay;
    await link.check();
    for (final s in [1, 2]) {
      await tester.pump(Duration(seconds: s));
      expect(find.text('Reconnecting…'), findsOneWidget);
      expect(find.text('Try again'), findsNothing);
    }
    await tester.pump(const Duration(seconds: 4));
    expect(find.textContaining('Can’t reach the relay'), findsOneWidget);
    expect(find.text('Try again'), findsOneWidget);

    // The network returns, but it takes one more try. Don't carry the
    // old network's warning or its 8-second backoff over to the new one.
    phone.platform.networkBack!();
    await tester.pump();
    expect(link.failures, 1);
    expect(find.text('Reconnecting…'), findsOneWidget);
    failure = null;
    await tester.pump(const Duration(seconds: 1));
    expect(phone.daemon!.connected, isTrue);
    expect(find.text('Reconnecting…'), findsNothing);
    await endPhone(tester, phone);
  });

  testWidgets('a timeout does not say the relay is unreachable', (
    tester,
  ) async {
    final fake = FakeDaemon([]);
    final phone = await startPhone(tester, fake, still: true);
    fake.answer = (input) => input is PingRequest
        ? throw connect.ConnectException(
            connect.Code.unavailable,
            'connection timed out',
            cause: Unreachable.timeout,
          )
        : null;
    await phone.link!.check();
    await tester.pump(const Duration(seconds: 1));
    expect(find.textContaining('connection timed out'), findsOneWidget);
    expect(find.textContaining('Can’t reach the relay'), findsNothing);
    expect(find.text('Try again'), findsOneWidget);
    await endPhone(tester, phone);
  });
}

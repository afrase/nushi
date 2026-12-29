// Before the socket opens there's no listener on its messages. A browser
// refusal must still reach the caller, without waiting for the dial timer.

import 'dart:async';

import 'package:connectrpc/connect.dart' as connect;
import 'package:daemon_transport/remote_transport.dart';
import 'package:test/test.dart';

/// Refuse the upgrade, or stop answering before or after it.
const _server = r'''
import 'dart:io';
import 'package:stream_channel/stream_channel.dart';

Future<void> hybridMain(StreamChannel<Object?> channel) async {
  final server = await HttpServer.bind(InternetAddress.loopbackIPv4, 0);
  server.listen((request) async {
    if (request.uri.path == '/silent') return;
    if (request.uri.path == '/waiting') {
      final ws = await WebSocketTransformer.upgrade(request);
      await ws.drain<void>();
      await ws.close();
      return;
    }
    request.response.statusCode = HttpStatus.serviceUnavailable;
    await request.response.close();
  });
  channel.sink.add('ws://127.0.0.1:${server.port}');
  await channel.stream.first;
  await server.close(force: true);
}
''';

void main() {
  late Uri relay;
  setUpAll(() async {
    final server = spawnHybridCode(_server);
    addTearDown(() => server.sink.add('done'));
    relay = Uri.parse(await server.stream.first as String);
  });

  test('a refused upgrade fails before the deadline', () async {
    final t = RelayTransport(
      PairedDaemon(relay, 'refused', (await KeyPair.make()).public),
      await KeyPair.make(),
    );
    addTearDown(t.close);
    await expectLater(
      t
          .makeRequest(Uri.parse('http://nushid/'), [])
          .timeout(const Duration(seconds: 5)),
      throwsA(
        isA<connect.ConnectException>().having(
          (e) => e.cause,
          'cause',
          Unreachable.relay,
        ),
      ),
    );
  });

  test('a silent relay still times out', () async {
    await expectLater(
      RelaySocket.connect(
        relay.resolve('/silent'),
        timeout: const Duration(milliseconds: 100),
      ),
      throwsA(isA<TimeoutException>()),
    );
  });

  test('an open socket with no handshake reply times out', () async {
    final ws = await RelaySocket.connect(relay.resolve('/waiting'));
    addTearDown(ws.close);
    await expectLater(
      Channel.open(
        ws,
        id: 'waiting',
        device: await KeyPair.make(),
        daemonKey: (await KeyPair.make()).public,
        wait: const Duration(milliseconds: 100),
      ),
      throwsA(isA<TimeoutException>()),
    );
  });
}

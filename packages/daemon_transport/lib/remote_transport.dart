/// Connect RPC to a Nushi daemon through a relay, end to end encrypted
/// with Noise (ADR 0034): pairing from the Mac's QR code, then an
/// [Http2ClientTransport] the generated client runs on.
library;

import 'dart:async';
import 'dart:convert';
import 'dart:typed_data';

import 'package:connectrpc/connect.dart' as connect;
import 'package:connectrpc/http2.dart';
import 'package:daemon_transport/src/channel.dart';
import 'package:daemon_transport/src/connection.dart';
import 'package:daemon_transport/src/websocket.dart';
import 'package:http2/transport.dart' as http2;
import 'package:noise/noise.dart';

export 'package:noise/noise.dart' show KeyPair;

export 'src/channel.dart' show Channel;
export 'src/gzip.dart' show Gzip;
export 'src/websocket.dart' show RelaySocket, maxMessage;

/// What the Mac's QR code holds: the relay, a one-time rendezvous id, the
/// daemon's public key and the one-time secret.
final class PairingOffer {
  /// An offer to pair through [relay] at [id] with the daemon whose key is
  /// [key], proved by [secret].
  new(this.relay, this.id, this.key, this.secret);

  /// Reads `nushi://pair?r=…&i=…&k=…&s=…`, or the same as a web app's
  /// link: `https://<host>/#pair?r=…`, the parameters in the fragment, so
  /// they never reach a server.
  factory parse(String qr) {
    var u = Uri.tryParse(qr.trim()) ?? Uri();
    if ((u.scheme == 'https' || u.scheme == 'http') &&
        u.fragment.startsWith('pair?') &&
        !u.hasQuery) {
      u = Uri.tryParse('nushi://${u.fragment}') ?? Uri();
    }
    final q = u.queryParameters;
    if (u.scheme != 'nushi' ||
        u.host != 'pair' ||
        [q['r'], q['i'], q['k'], q['s']].contains(null)) {
      throw const FormatException('not a Nushi pairing code');
    }
    final Uint8List key;
    final Uint8List secret;
    final relay = Uri.tryParse(q['r']!);
    try {
      (key, secret) = (_unb64(q['k']!), _unb64(q['s']!));
    } on FormatException {
      throw const FormatException('not a Nushi pairing code');
    }
    if (relay == null || relay.scheme != 'wss' && relay.scheme != 'ws') {
      throw const FormatException('not a Nushi pairing code');
    }
    if (key.length != 32 || secret.length != 32) {
      throw const FormatException('not a Nushi pairing code');
    }
    return PairingOffer(relay, q['i']!, key, secret);
  }

  /// The relay both sides meet at.
  final Uri relay;

  /// The one-time rendezvous id.
  final String id;

  /// The daemon's public key (32 bytes).
  final Uint8List key;

  /// The one-time secret (32 bytes), mixed into the handshake.
  final Uint8List secret;
}

Uint8List _unb64(String s) => base64Url.decode(base64Url.normalize(s));

/// A daemon a phone has paired with: what the phone keeps, beside its own
/// key.
final class PairedDaemon {
  /// The daemon at [id] on [relay], whose public key is [key].
  new(this.relay, this.id, this.key);

  /// The relay the daemon waits at.
  final Uri relay;

  /// The daemon's long-lived rendezvous id.
  final String id;

  /// The daemon's public key (32 bytes).
  final Uint8List key;
}

/// Why a dial didn't reach the daemon: the cause of the `unavailable`
/// [connect.ConnectException] a call fails with then.
enum Unreachable {
  /// The connection took too long, without a more specific failure.
  timeout,

  /// The relay itself: no network, or the relay is down.
  relay,

  /// No daemon waits at the relay: the Mac is asleep or offline, or its
  /// remote access is off.
  mac,

  /// The daemon was there but didn't answer this phone (it was revoked, or
  /// the link broke during the handshake).
  answer,
}

/// The Mac refused the phone (Deny, or no answer in time).
final class PairingRefused implements Exception {
  @override
  String toString() => 'The Mac refused the phone';
}

Uri _at(Uri relay, String side, String id) => relay.replace(
  pathSegments: [
    ...relay.pathSegments.where((s) => s.isNotEmpty),
    'v1',
    side,
    id,
  ],
);

/// Pairs [device] from [offer]: the handshake, then the phone's [name]
/// (and [kind], "web" for the web app).
/// [onCode] gets the code to show while the Mac's user compares it and
/// allows the phone; with no answer within [wait] (the Mac gives up after
/// 2 minutes) the code is stale and it fails. Returns the daemon, and a
/// transport already connected on the pairing's channel.
Future<(PairedDaemon, RelayTransport)> pair(
  PairingOffer offer, {
  required KeyPair device,
  required String name,
  required void Function(String code) onCode,
  String? kind,
  Duration wait = const Duration(seconds: 150),
}) async {
  final ws = await RelaySocket.connect(_at(offer.relay, 'dial', offer.id));
  final ch = await Channel.open(
    ws,
    id: offer.id,
    device: device,
    daemonKey: offer.key,
    secret: offer.secret,
  );
  ch.outgoing.add(utf8.encode(jsonEncode({'name': name, 'kind': ?kind})));
  onCode(ch.code);
  Object? daemon;
  try {
    final reply = await ch.read().timeout(wait, onTimeout: () => null);
    if (reply != null) {
      daemon = (jsonDecode(utf8.decode(reply)) as Map)['daemon'];
    }
  } on Object {
    daemon = null; // a reply that isn't one: refused
  }
  if (daemon is! String || daemon.isEmpty) {
    await ch.close();
    throw PairingRefused();
  }
  final paired = PairedDaemon(offer.relay, daemon, offer.key);
  return (paired, RelayTransport(paired, device).._use(ch));
}

/// An [Http2ClientTransport] to a paired daemon through its relay.
///
/// One channel carries every call. A channel that stops taking streams is
/// dropped, and the next call dials the relay again (IK). A failed dial or
/// a lost channel reaches the caller as a [connect.ConnectException]
/// `unavailable`.
final class RelayTransport implements Http2ClientTransport {
  /// A transport to [daemon] as the phone whose key is [device].
  new(this.daemon, this.device);

  /// The daemon to dial. Its id changes when another device is revoked:
  /// when `Remote.id` names another, keep that one with `Remote.key`, and
  /// set it here for the next channel.
  PairedDaemon daemon;

  /// The phone's own key.
  final KeyPair device;

  final _conn = SharedConnection();
  Channel? _channel; // _conn.current's
  Future<http2.ClientTransportConnection>? _dialing;
  int _generation = 0; // a reset starts another: a dial from before is dropped
  bool _closed = false;

  @override
  Future<http2.ClientTransportStream> makeRequest(
    Uri uri,
    List<http2.Header> headers,
  ) => _conn.request(
    () async {
      if (_closed) throw _unavailable('closed', null);
      return _conn.current ?? await (_dialing ??= _dialOnce());
    },
    headers,
    mapError: _map,
    closing: () => _unavailable('connection closing', null),
  );

  /// Whether a channel is up (it may still turn out dead: a phone that
  /// was asleep holds sockets the network dropped).
  bool get live => _conn.current?.isOpen ?? false;

  /// The bytes the live channel has moved either way ([Channel.moved]), 0
  /// with none: a ping late behind an upload is told from a dead link by
  /// this growing meanwhile.
  int get moved => _conn.current == null ? 0 : _channel?.moved ?? 0;

  /// Closes the channel for good: calls still open on it fail, and no
  /// call dials again.
  Future<void> close() async {
    _closed = true;
    await reset();
  }

  /// Drops the channel (one that stopped answering) and any dial under
  /// way: calls on it fail, and the next call dials anew.
  Future<void> reset() async {
    _generation++;
    _dialing = null;
    final conn = _conn.current;
    _conn.current = null;
    await conn?.terminate();
  }

  Future<http2.ClientTransportConnection> _dialOnce() {
    final generation = _generation;
    Future<http2.ClientTransportConnection>? dialing;
    return dialing = _dial(generation).whenComplete(() {
      if (identical(_dialing, dialing)) _dialing = null;
    });
  }

  Future<http2.ClientTransportConnection> _dial(int generation) async {
    RelaySocket? ws;
    final Channel ch;
    try {
      ws = await RelaySocket.connect(_at(daemon.relay, 'dial', daemon.id));
      ch = await Channel.open(
        ws,
        id: daemon.id,
        device: device,
        daemonKey: daemon.key,
      );
    } on TimeoutException catch (e) {
      final stage = ws == null ? 'relay connection' : 'handshake';
      throw _unavailable('$stage timed out', e, Unreachable.timeout);
    } on Object catch (e) {
      if (ws == null) {
        throw _unavailable("couldn't reach the relay", e, Unreachable.relay);
      }
      // The relay says when no daemon waits at the id (4404).
      throw ws.closeCode == 4404
          ? _unavailable('no Mac at the relay', e, Unreachable.mac)
          : _unavailable("the Mac didn't answer", e, Unreachable.answer);
    }
    if (generation != _generation || _closed) {
      await ch.close(); // reset or closed while it dialled
      throw _unavailable('the link was dropped', null);
    }
    return _use(ch);
  }

  http2.ClientTransportConnection _use(Channel ch) {
    final conn = http2.ClientTransportConnection.viaStreams(
      ch.incoming,
      ch.outgoing,
    );
    _conn.current = conn;
    _channel = ch;
    conn.onActiveStateChanged = (_) {
      if (!conn.isOpen) _conn.drop(conn);
    };
    return conn;
  }
}

connect.ConnectException _unavailable(
  String what,
  Object? cause, [
  Unreachable? why,
]) => connect.ConnectException(
  connect.Code.unavailable,
  'daemon unavailable: $what${cause == null ? '' : ' ($cause)'}',
  cause: why ?? cause,
);

/// A lost channel's errors as `unavailable`. HTTP/2 runs over the Noise
/// channel's streams here, so no socket error reaches this layer.
Object _map(Object e) => switch (e) {
  http2.TransportException() ||
  http2.StreamTransportException() => _unavailable('connection lost', e),
  _ => e,
};

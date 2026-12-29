import 'dart:async';

import 'package:daemon_transport/remote_transport.dart' show Unreachable;
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/motion/motion.dart';
import 'package:nushi/motion/slides.dart';
import 'package:nushi/native/conventions.dart';
import 'package:nushi/phone/link.dart';
import 'package:nushi/phone/phone.dart';
import 'package:nushi/phone/ui.dart';
import 'package:nushi/text/clock.dart';
import 'package:nushi/theme/theme.dart';

/// Shows a slow reply even while connected. After a failure, a quiet
/// "Reconnecting…" at first; after a few tries, why it can't reach the
/// Mac and when it was last seen, with Try again and Details.
class ConnectionBar extends StatelessWidget {
  const new(this.phone, {super.key});

  final Phone phone;

  @override
  Widget build(BuildContext context) {
    final link = phone.link;
    final daemon = phone.daemon;
    if (link == null || daemon == null) return const BarSlide(child: null);
    return ListenableBuilder(
      listenable: Listenable.merge([link, daemon]),
      builder: (context, _) => BarSlide(
        child: daemon.connected && link.delay == null
            ? null
            : _bar(context, link),
      ),
    );
  }

  static String _status(Link link) => switch (link.delay) {
    LinkDelay.connecting => 'Slow to connect. Still trying…',
    LinkDelay.waiting => 'Waiting for your ${phoneHost.machine}…',
    LinkDelay.transferring => 'Slow connection. Data is still moving.',
    null => link.answered ? 'Reconnecting…' : 'Connecting…',
  };

  Widget _bar(BuildContext context, Link link) {
    final t = NushiTheme.of(context).t;
    final down = link.showFailure;
    final small = phoneText(context, size: 14);
    final still = reduceMotion(context);
    // "Reconnecting…" and "Can't reach your Mac" crossfade, the bar easing
    // to the new one's height (at once under Reduce Motion).
    return Semantics(
      liveRegion: true,
      child: AnimatedContainer(
        duration: still ? Duration.zero : Motion.quick,
        color: down ? t.crashedSoft : t.raised,
        child: EaseSize(
          alignment: Alignment.topCenter,
          child: AnimatedSwitcher(
            duration: still ? Duration.zero : Motion.quick,
            layoutBuilder: (current, previous) => Stack(
              alignment: Alignment.topCenter,
              children: [...previous, ?current],
            ),
            child: Padding(
              key: ValueKey(down),
              padding: const EdgeInsets.fromLTRB(16, 6, 4, 6),
              child: !down
                  ? Row(
                      children: [
                        const PhoneSpinner(),
                        const SizedBox(width: 10),
                        Expanded(child: Text(_status(link), style: small)),
                        const SizedBox(height: touch),
                      ],
                    )
                  : _down(context, link),
            ),
          ),
        ),
      ),
    );
  }

  /// Why it can't reach the Mac, with Try again and Details beside it, or
  /// under it where text is too large for its words to be whole beside
  /// them.
  static Widget _down(BuildContext context, Link link) {
    final t = NushiTheme.of(context).t;
    final muted = phoneText(context, size: 13, color: t.textSecondary);
    final words = Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      mainAxisSize: MainAxisSize.min,
      children: [
        Text(
          link.asked && !link.trying
              ? "Still can't reach your ${phoneHost.machine}"
              : "Can't reach your ${phoneHost.machine}",
          style: phoneText(
            context,
            size: 14,
          ).copyWith(fontWeight: FontWeight.w600),
        ),
        Text(reason(link.why), style: muted),
        // Keep the time separate from the reason.
        if (link.seen case final s?) Text(seenAt(s), style: muted),
      ],
    );
    final again = link.trying
        ? const SizedBox(
            width: touch * 2,
            height: touch,
            // design: Try again's own wait, in its room
            child: Center(child: PhoneSpinner()),
          )
        : PhoneLink('Try again', onTap: () => link.check(user: true));
    final details = PhoneIcon(
      Icons.info_outline,
      label: 'Details',
      onTap: () => _details(context, link),
    );
    final media = MediaQuery.of(context);
    if (media.size.width >= media.textScaler.scale(_beside)) {
      return Row(
        children: [
          Expanded(child: words),
          again,
          details,
        ],
      );
    }
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Padding(padding: const EdgeInsets.only(right: 12), child: words),
        Row(
          mainAxisAlignment: MainAxisAlignment.end,
          children: [again, details],
        ),
      ],
    );
  }

  /// The narrowest screen, for text at its own size, with the buttons
  /// beside the words.
  static const _beside = 240.0;

  static void _details(BuildContext context, Link link) => unawaited(
    showDialog<void>(
      context: context,
      builder: (context) => nushiDialog(
        'Connection',
        SelectableText(
          [
            'Failed attempts: ${link.failures}',
            if (link.next case final n?)
              'Retrying in ${n.difference(DateTime.now()).inSeconds} s',
            if (link.error case final e?) '$e',
          ].join('\n\n'),
        ),
        [Button(label: 'Close', onPressed: () => Navigator.of(context).pop())],
      ),
    ),
  );
}

/// Why the Mac can't be reached, in a few words.
String reason(Unreachable? why) => switch (why) {
  Unreachable.timeout => 'The connection timed out. Nushi will keep trying.',
  Unreachable.mac => 'Check that it’s awake, online and has Remote access on.',
  Unreachable.relay => 'Can’t reach the relay. Check this phone’s connection.',
  Unreachable.answer =>
    'No response. Check whether Remote access on your '
        '${phoneHost.machine} still lists this phone.',
  null => 'The connection failed',
};

/// "Last seen 10:42", or with the day when it wasn't today.
String seenAt(DateTime s, {DateTime? now}) {
  final n = now ?? clock();
  final time = '${two(s.hour)}:${two(s.minute)}';
  if (s.year == n.year && s.month == n.month && s.day == n.day) {
    return 'Last seen $time';
  }
  return 'Last seen ${months[s.month - 1].substring(0, 3)} ${s.day}, $time';
}

/// The daemon is below the app's floor (ADR 0004): the phone keeps
/// working, and says that only the computer's app updates it. Its own row
/// under the connection's bar, sliding in; no action, as there is none to
/// take here.
class OldDaemonBar extends StatelessWidget {
  const new(this.phone, {super.key});

  final Phone phone;

  @override
  Widget build(BuildContext context) {
    final daemon = phone.daemon;
    if (daemon == null) return const BarSlide(child: null);
    return ListenableBuilder(
      listenable: daemon,
      builder: (context, _) =>
          BarSlide(child: daemon.belowFloor ? _bar(context) : null),
    );
  }

  Widget _bar(BuildContext context) {
    final t = NushiTheme.of(context).t;
    return Semantics(
      liveRegion: true,
      child: ColoredBox(
        color: t.needsSoft,
        child: Padding(
          padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 6),
          child: Row(
            children: [
              Icon(Icons.system_update_alt, size: 20, color: t.needs),
              const SizedBox(width: 10),
              Expanded(
                child: Text(
                  updateOnMac,
                  style: phoneText(
                    context,
                    size: 14,
                  ).copyWith(fontWeight: FontWeight.w600),
                ),
              ),
              const SizedBox(height: touch),
            ],
          ),
        ),
      ),
    );
  }
}

/// A newer version of the app is installed and waits: Reload brings it in
/// (the service worker never swaps it under a running page).
class UpdateBar extends StatelessWidget {
  const new(this.phone, {super.key});

  final Phone phone;

  @override
  Widget build(BuildContext context) => ValueListenableBuilder(
    valueListenable: phone.platform.updateReady,
    builder: (context, ready, _) =>
        BarSlide(child: ready ? _bar(context) : null),
  );

  Widget _bar(BuildContext context) {
    final t = NushiTheme.of(context).t;
    return ColoredBox(
      color: t.raised,
      child: Padding(
        padding: const EdgeInsets.only(left: 16, right: 4),
        child: Row(
          children: [
            Expanded(
              child: Text(
                'Nushi was updated',
                style: phoneText(context, size: 14),
              ),
            ),
            PhoneLink('Reload', onTap: phone.platform.applyUpdate),
          ],
        ),
      ),
    );
  }
}

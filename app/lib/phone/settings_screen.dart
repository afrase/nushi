import 'dart:async';

import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/native/conventions.dart';
import 'package:nushi/phone/groups.dart';
import 'package:nushi/phone/phone.dart';
import 'package:nushi/phone/subscription.dart';
import 'package:nushi/phone/ui.dart';
import 'package:nushi/settings/remote.dart' show keyFingerprint;
import 'package:nushi/text/plain_text.dart';
import 'package:nushi/theme/theme.dart';

/// The phone's settings: the relay, this device's name, notifications, and
/// Forget this Mac.
class SettingsScreen extends StatelessWidget {
  const new(this.phone, {super.key});

  final Phone phone;

  Future<void> _forget(BuildContext context) async {
    final machine = phoneHost.machine;
    final sure = await confirm(
      context,
      'Forget this $machine?',
      'This device deletes its pairing key. Pairing again creates a new key. '
          'The $machine still lists this device until you choose Revoke there.',
      'Forget',
      destructive: true,
    );
    if (sure) {
      await phone.forget();
      if (context.mounted) Navigator.of(context).popUntil((r) => r.isFirst);
    }
  }

  @override
  Widget build(BuildContext context) {
    final machine = phoneHost.machine;
    final heading = capital(machine);
    final theme = NushiTheme.of(context);
    final t = theme.t;
    return ListenableBuilder(
      listenable: Listenable.merge([phone, ?phone.daemon]),
      builder: (context, _) {
        final connected = phone.daemon?.connected ?? false;
        final note = switch (phone.push) {
          PushState.unsupported =>
            'Notifications work once Nushi is on the Home Screen.',
          PushState.denied =>
            'Notifications are off for Nushi in the phone’s Settings.',
          _ when !connected => 'Connect to the $machine to change this.',
          _ =>
            'Get notified when a chat finishes or needs you. '
                'Notifications never include chat content.',
        };
        // Whether notifications can be turned on or off now.
        final canFlip =
            phone.canPush && phone.push != PushState.denied && connected;
        return PhoneScreen(
          title: 'Settings',
          body: ListView(
            padding: const EdgeInsets.only(bottom: 24),
            children: [
              PhoneGroup(
                title: heading,
                rows: [
                  _Info(
                    'Connection',
                    connected ? 'Connected' : 'Not connected',
                    dot: connected ? t.done : t.textMuted,
                  ),
                  _Info('This device', phone.name),
                  _Info(
                    'Relay',
                    phone.paired?.relay.toString() ?? '',
                    long: true,
                  ),
                  // Whole, to compare with the one the computer shows.
                  _Info(
                    "$heading's key",
                    phone.paired == null
                        ? ''
                        : keyFingerprint(phone.paired!.key),
                    long: true,
                    style: theme.code(t.textSecondary, size: 14),
                  ),
                ],
              ),
              PhoneGroup(
                rows: [_PushRow(phone, note: note, canFlip: canFlip)],
              ),
              // Apart from the rest, and red: it ends the pairing.
              PhoneColumn(
                child: Padding(
                  padding: const EdgeInsets.fromLTRB(
                    PhoneGroup.margin,
                    40,
                    PhoneGroup.margin,
                    0,
                  ),
                  child: PhoneButton(
                    phone.forgetting ? 'Forgetting…' : 'Forget this $machine',
                    destructive: true,
                    onTap: phone.forgetting ? null : () => _forget(context),
                  ),
                ),
              ),
            ],
          ),
        );
      },
    );
  }
}

/// Notifications' row: the app's one on/off (solid off track, the same
/// knob either way); the whole row flips it, as a switch's row did, so
/// the touch target is the row's, not the pill's. A flip shows at once
/// and holds while it's asked (the browser's question, then the
/// daemon's), a second flip meanwhile doing nothing; then the phone's
/// state wins, and a failure says why (ADR 0153).
class _PushRow extends StatefulWidget {
  const new(this.phone, {required this.note, required this.canFlip});

  final Phone phone;
  final String note;
  final bool canFlip;

  @override
  State<_PushRow> createState() => _PushRowState();
}

class _PushRowState extends State<_PushRow> {
  bool? _to; // what a flip asked for, while it's asked

  Future<void> _flip({required bool on}) async {
    if (_to != null) return;
    final toasts = Toasts.maybeOf(context);
    setState(() => _to = on);
    String? why;
    try {
      why = await widget.phone.setPush(on: on);
    } on Object catch (e) {
      why = errorText(e);
    }
    if (mounted) setState(() => _to = null);
    if (why != null) showFailure(toasts, why, replace: true);
  }

  @override
  Widget build(BuildContext context) {
    final t = NushiTheme.of(context).t;
    final on = _to ?? widget.phone.push == PushState.on;
    final canFlip = widget.canFlip;
    return MergeSemantics(
      // design: a switch's row, which a Tap would make a button
      child: ListTile(
        enabled: canFlip,
        contentPadding: const EdgeInsets.symmetric(horizontal: 16),
        // design: the toggle shows the flip at once; its errors are shown
        onTap: canFlip ? () => unawaited(_flip(on: !on)) : null,
        title: Text('Notifications', style: phoneText(context)),
        subtitle: Text(
          widget.note,
          style: phoneText(context, color: t.textSecondary, size: 13),
        ),
        trailing: Toggle(
          value: on,
          onChanged: canFlip ? (to) => unawaited(_flip(on: to)) : null,
        ),
      ),
    );
  }
}

/// A group's row that says something: [label], and [value] at the row's
/// end, or under it when it's [long] or the screen has little room for the
/// text's size. A long press selects the value.
class _Info extends StatelessWidget {
  const new(this.label, this.value, {this.long = false, this.dot, this.style});

  final String label;
  final String value;
  final bool long;

  /// A state's colour, for a dot before the value that names it.
  final Color? dot;

  /// The value's text, when not the phone's.
  final TextStyle? style;

  @override
  Widget build(BuildContext context) {
    final t = NushiTheme.of(context).t;
    final mq = MediaQuery.of(context);
    final under = long || mq.size.width / mq.textScaler.scale(1) < 300;
    final said = SelectableText(
      value,
      textAlign: under ? TextAlign.start : TextAlign.end,
      style: style ?? phoneText(context, color: t.textSecondary),
    );
    final shown = switch (dot) {
      final color? => Row(
        mainAxisSize: MainAxisSize.min,
        spacing: 8,
        children: [
          Container(
            width: 8,
            height: 8,
            decoration: BoxDecoration(color: color, shape: BoxShape.circle),
          ),
          Flexible(child: said),
        ],
      ),
      null => said,
    };
    final name = Text(label, style: phoneText(context));
    return ConstrainedBox(
      constraints: const BoxConstraints(minHeight: touch + 4),
      child: Padding(
        padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 10),
        child: under
            ? Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                spacing: 2,
                children: [name, shown],
              )
            : Row(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  name,
                  const SizedBox(width: 16),
                  Expanded(
                    child: Align(
                      alignment: Alignment.centerRight,
                      child: shown,
                    ),
                  ),
                ],
              ),
      ),
    );
  }
}

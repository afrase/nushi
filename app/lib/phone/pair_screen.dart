import 'dart:async';

import 'package:daemon_transport/remote_transport.dart' show PairingRefused;
import 'package:flutter/services.dart';
import 'package:nushi/controls/phone_input.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/phone/connection_bar.dart';
import 'package:nushi/phone/phone.dart';
import 'package:nushi/phone/scan_screen.dart';
import 'package:nushi/phone/ui.dart';
import 'package:nushi/theme/theme.dart';

/// Pairing with a Mac (ADR 0054): Scan its QR code with the camera, or
/// paste the link its Pair dialog copies; then the code both screens show.
/// In Safari, before Nushi is on the Home Screen, it says how to put it
/// there first: the Home Screen app keeps its storage apart from Safari's,
/// so pairing must happen inside it. Opened from the Mac's QR code by the
/// iPhone's Camera (which opens Safari), it says to open Nushi and scan
/// there, and offers the link to copy.
class PairScreen extends StatefulWidget {
  const new(this.phone, {super.key});

  final Phone phone;

  @override
  State<PairScreen> createState() => _PairScreenState();
}

class _PairScreenState extends State<PairScreen> {
  late final _link = TextEditingController(
    text: widget.phone.platform.openedWith ?? '',
  );
  late final _name = TextEditingController(
    text: widget.phone.platform.iPhone ? 'iPhone' : 'Web browser',
  );
  bool _pairing = false;
  String _error = '';

  @override
  void initState() {
    super.initState();
    final platform = widget.phone.platform
      ..onPairLink = (link) => setState(() {
        _link.text = link;
      });
    // Opened with a link inside the Home Screen app (no other page can
    // open it there): pair at once; the code check still stands.
    if (platform.openedWith != null && platform.installed && platform.iPhone) {
      WidgetsBinding.instance.addPostFrameCallback((_) {
        if (mounted) unawaited(_pair());
      });
    }
  }

  /// Scans the Mac's QR code, then pairs with it.
  Future<void> _scan() async {
    final link = await Navigator.of(context)
        .push<String>(MaterialPageRoute(builder: (_) => const ScanScreen()));
    if (link == null || !mounted) return;
    setState(() => _link.text = link);
    await _pair();
  }

  @override
  void dispose() {
    widget.phone.platform.onPairLink = null;
    _link.dispose();
    _name.dispose();
    super.dispose();
  }

  Future<void> _pair() async {
    setState(() {
      _pairing = true;
      _error = '';
    });
    try {
      await widget.phone.pair(_link.text, _name.text);
    } on WrongRelay catch (e) {
      _error = '$e.';
    } on FormatException {
      _error = 'Invalid pairing link. Copy the link again from your computer.';
    } on TimeoutException {
      _error = 'The connection timed out. Try pairing again.';
    } on PairingRefused {
      _error = 'Pairing was denied or timed out. Try again from your computer.';
    } on Object catch (e) {
      // A relay that can't be reached says so ("Connection refused"), not
      // that the Mac refused.
      _error = "Couldn't pair: $e";
    } finally {
      if (mounted) setState(() => _pairing = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final t = NushiTheme.of(context).t;
    final platform = widget.phone.platform;
    final notInstalled = platform.iPhone && !platform.installed;
    final muted = phoneText(context, color: t.textSecondary, size: 15);
    return ListenableBuilder(
      listenable: widget.phone,
      builder: (context, _) {
        final code = widget.phone.pairing;
        return PhoneScreen(
          title: 'Pair with your computer',
          body: ListView(
            padding: const EdgeInsets.fromLTRB(16, 16, 16, 24),
            children: [
              UpdateBar(widget.phone),
              if (notInstalled && platform.openedWith != null) ...[
                Text(
                  'Pair from your Home Screen',
                  style: phoneText(context, weight: FontWeight.w600),
                ),
                const SizedBox(height: 8),
                Text(
                  'Tap Copy link here. Open Nushi from your Home Screen and '
                  'tap Scan QR code, or paste the link into Pairing link and '
                  'tap Pair. Safari and Nushi store pairings separately. If '
                  'Nushi is missing, tap Share › Add to Home Screen.',
                  style: muted,
                ),
                const SizedBox(height: 12),
                PhoneButton(
                  'Copy link',
                  onTap: () => Clipboard.setData(
                    ClipboardData(text: platform.openedWith!),
                  ),
                ),
                const SizedBox(height: 28),
              ] else if (notInstalled) ...[
                Text(
                  'Add Nushi to the Home Screen first',
                  style: phoneText(context, weight: FontWeight.w600),
                ),
                const SizedBox(height: 8),
                Text(
                  'Tap Share › Add to Home Screen. Open Nushi from your Home '
                  'Screen to pair. It stores pairings separately from Safari '
                  'and is the only version that receives notifications.',
                  style: muted,
                ),
                const SizedBox(height: 28),
              ],
              if (code != null) ...[
                Text(
                  'Compare this code with the one on your computer.',
                  style: muted,
                ),
                const SizedBox(height: 8),
                Text(
                  code,
                  textAlign: TextAlign.center,
                  style: NushiTheme.of(context)
                      // design: the pairing code, large to read off
                      .code(t.text, size: 40)
                      .copyWith(letterSpacing: 4),
                ),
                const SizedBox(height: 8),
                Text(
                  'On your computer, choose Allow if the codes match. '
                  'Otherwise, choose Deny.',
                  style: muted,
                ),
              ] else if (!notInstalled) ...[
                Text(
                  'On your computer: Settings › Remote access › Pair a phone.',
                  style: muted,
                ),
                const SizedBox(height: 16),
                TextField(
                  controller: _name,
                  style: phoneText(context),
                  decoration: const InputDecoration(
                    labelText: 'Device name on your computer',
                  ),
                ).nativeOnPhone(context),
                const SizedBox(height: 16),
                PhoneButton(
                  _pairing ? 'Connecting…' : 'Scan QR code',
                  primary: _link.text.trim().isEmpty,
                  onTap: _pairing ? null : _scan,
                ),
                const SizedBox(height: 24),
                TextField(
                  controller: _link,
                  autocorrect: false,
                  enableSuggestions: false,
                  maxLines: 3,
                  minLines: 1,
                  style: phoneText(context, size: PhoneArea.textSize),
                  decoration: const InputDecoration(
                    labelText: 'Pairing link',
                    hintText: 'Paste pairing link',
                  ),
                  onChanged: (_) => setState(() {}),
                ).nativeOnPhone(context),
                const SizedBox(height: 12),
                PhoneButton(
                  'Pair',
                  primary: _link.text.trim().isNotEmpty,
                  onTap: _pairing || _link.text.trim().isEmpty ? null : _pair,
                ),
              ],
              if (_error.isNotEmpty) ...[
                const SizedBox(height: 16),
                Text(_error, style: phoneText(context, color: t.crashed)),
              ],
            ],
          ),
        );
      },
    );
  }
}

import 'package:flutter/services.dart';
import 'package:nushi/chats/status.dart';
import 'package:nushi/controls/phone_input.dart';
import 'package:nushi/controls/plain_tabs.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/keys/composing.dart';
import 'package:nushi/native/conventions.dart';
import 'package:nushi/phone/inbox.dart';
import 'package:nushi/phone/ui.dart';
import 'package:nushi/text/plain_text.dart';
import 'package:nushi/theme/theme.dart';

/// The card at the top of the chats that holds those that need the user:
/// its heading with how many, over their [rows].
class NeedsCard extends StatelessWidget {
  const new({required this.count, required this.rows, super.key});

  final int count;
  final Widget rows;

  @override
  Widget build(BuildContext context) {
    final t = NushiTheme.of(context).t;
    return Container(
      margin: const EdgeInsets.fromLTRB(12, 4, 12, 4),
      padding: const EdgeInsets.only(top: 4),
      clipBehavior: Clip.antiAlias, // a pressed row's tint
      decoration: BoxDecoration(
        color: t.needsWash,
        borderRadius: BorderRadius.circular(NushiTheme.panel),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Padding(
            padding: const EdgeInsets.fromLTRB(16, 8, 16, 2),
            child: Semantics(
              header: true,
              label: 'Needs you, $count',
              excludeSemantics: true,
              child: Row(
                children: [
                  CustomPaint(
                    size: const Size.square(ChatDot.size * 2),
                    painter: StatusMark(t.needs, halo: t.needsSoft),
                  ),
                  const SizedBox(width: 8),
                  Flexible(
                    child: Text(
                      'Needs you',
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: phoneText(
                        context,
                        size: 13,
                        weight: FontWeight.w600,
                        color: t.needs,
                      ),
                    ),
                  ),
                  const SizedBox(width: 8),
                  Container(
                    padding: const EdgeInsets.symmetric(
                      horizontal: 7,
                      vertical: 1,
                    ),
                    decoration: BoxDecoration(
                      color: t.needsSoft,
                      borderRadius: BorderRadius.circular(NushiTheme.pill),
                    ),
                    child: Text(
                      '$count',
                      style: phoneText(
                        context,
                        size: 12,
                        weight: FontWeight.w600,
                        color: t.needs,
                      ),
                    ),
                  ),
                ],
              ),
            ),
          ),
          rows,
        ],
      ),
    );
  }
}

/// [child], a row of a list, with a hairline over it unless it's the
/// [first], from where the rows' titles start.
class Lined extends StatelessWidget {
  const new({required this.first, required this.child, super.key});

  final bool first;
  final Widget child;

  @override
  Widget build(BuildContext context) => Column(
    crossAxisAlignment: CrossAxisAlignment.stretch,
    children: [
      Container(
        height: first ? 0 : 1,
        margin: const EdgeInsets.only(left: 64, right: 16),
        color: NushiTheme.of(context).t.line,
      ),
      child,
    ],
  );
}

/// Recent and Pinned, the app's one look for tabs (ADR 0071) at a
/// finger's size. While a search is on, each says how many it found
/// ([found]), so matches under the other tab aren't missed.
class InboxTabs extends StatelessWidget {
  const new({required this.tab, required this.onPick, super.key, this.found});

  final InboxTab tab;
  final int Function(InboxTab tab)? found;
  final ValueChanged<InboxTab> onPick;

  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.fromLTRB(8, 6, 8, 2),
    child: TabLine(
      value: tab,
      child: Row(
        children: [
          for (final v in InboxTab.values)
            Flexible(
              child: Semantics(
                selected: v == tab,
                child: Pressable(
                  onTap: () => onPick(v),
                  builder: (context, look) => _face(context, v, look),
                ),
              ),
            ),
        ],
      ),
    ),
  );

  Widget _face(BuildContext context, InboxTab v, ControlLook look) {
    final t = NushiTheme.of(context).t;
    final ink = tabText(t, showing: v == tab, hover: look.hover);
    return Container(
      constraints: const BoxConstraints(minHeight: touch),
      padding: const EdgeInsets.symmetric(horizontal: 8),
      foregroundDecoration: focusRing(t, look),
      child: Center(
        widthFactor: 1,
        heightFactor: 1,
        child: TabFace(
          id: v,
          showing: v == tab,
          child: Padding(
            padding: const EdgeInsets.symmetric(vertical: 8),
            child: Row(
              mainAxisSize: MainAxisSize.min,
              children: [
                if (v == InboxTab.pinned) ...[
                  Icon(Icons.push_pin_outlined, size: 15, color: ink),
                  const SizedBox(width: 4),
                ],
                Flexible(
                  child: Text(
                    capital(v.name),
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: phoneText(
                      context,
                      size: 14,
                      weight: FontWeight.w600,
                      color: ink,
                    ),
                  ),
                ),
                if (found?.call(v) case final n?) ...[
                  const SizedBox(width: 6),
                  Text(
                    '$n',
                    semanticsLabel: n == 1 ? '1 match' : '$n matches',
                    style: phoneText(context, size: 12, color: ink),
                  ),
                ],
              ],
            ),
          ),
        ),
      ),
    );
  }
}

/// The field that filters the chats, with what closes it.
class InboxSearch extends StatelessWidget {
  const new({
    required this.controller,
    required this.focusNode,
    required this.onClose,
    super.key,
  });

  final TextEditingController controller;
  final FocusNode focusNode;
  final VoidCallback onClose;

  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.fromLTRB(12, 4, 12, 8),
    child: CallbackShortcuts(
      bindings: {const SingleActivator(LogicalKeyboardKey.escape): onClose},
      // Not while an input method composes: Esc is its own then.
      child: ComposingKeys(
        child: TextField(
          controller: controller,
          focusNode: focusNode,
          autofocus: true,
          autocorrect: false,
          textInputAction: TextInputAction.search,
          style: phoneText(context),
          decoration: InputDecoration(
            hintText: 'Search chats and projects',
            prefixIcon: Icon(
              Icons.search,
              size: 20,
              color: NushiTheme.of(context).t.textMuted,
            ),
            prefixIconConstraints: const BoxConstraints(
              minWidth: touch,
              minHeight: touch,
            ),
            suffixIcon: PhoneIcon(
              Icons.close,
              label: 'Close search',
              onTap: onClose,
            ),
            suffixIconConstraints: const BoxConstraints(minHeight: touch),
          ),
        ).nativeOnPhone(context),
      ),
    ),
  );
}

/// That the link is down, in one line: over a search's matches where
/// there's no room for the connection's bar, nor for [InboxBar], which
/// says it otherwise.
class NotConnected extends StatelessWidget {
  const new({super.key});

  @override
  Widget build(BuildContext context) {
    final t = NushiTheme.of(context).t;
    return Semantics(
      liveRegion: true,
      child: Padding(
        padding: const EdgeInsets.fromLTRB(16, 0, 16, 4),
        child: Row(
          children: [
            Icon(Icons.cloud_off_outlined, size: 14, color: t.textSecondary),
            const SizedBox(width: 6),
            Expanded(
              child: Text(
                'Not connected',
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                style: phoneText(context, size: 12, color: t.textSecondary),
              ),
            ),
          ],
        ),
      ),
    );
  }
}

/// The bar at the bottom of the chats, by the thumb: the computer this
/// phone is paired with and whether it's connected, which opens Settings
/// ([onDevice]), and New chat, off while there's no link ([onNew] null).
/// The computer has no name the phone knows, so it's called what it is.
/// Where large text leaves its words no room, its icon stands for them.
class InboxBar extends StatelessWidget {
  const new({
    required this.connected,
    required this.onDevice,
    required this.onNew,
    super.key,
  });

  final bool connected;
  final VoidCallback onDevice;
  final VoidCallback? onNew;

  @override
  Widget build(BuildContext context) {
    final t = NushiTheme.of(context).t;
    final mq = MediaQuery.of(context);
    final worded = mq.size.width / mq.textScaler.scale(1) >= 220;
    final name = 'Your ${phoneHost.machine}';
    final state = connected ? 'Connected' : 'Not connected';
    return Container(
      padding: const EdgeInsets.fromLTRB(8, 8, 16, 8),
      decoration: BoxDecoration(
        border: Border(top: BorderSide(color: t.line)),
      ),
      child: Row(
        children: [
          Expanded(
            child: Align(
              alignment: AlignmentDirectional.centerStart,
              child: Tap(
                onTap: onDevice,
                padding: const EdgeInsets.symmetric(horizontal: 8),
                child: Row(
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    Icon(
                      connected ? Icons.laptop_mac : Icons.cloud_off_outlined,
                      size: 20,
                      color: t.textSecondary,
                      semanticLabel: worded ? null : '$name, $state',
                    ),
                    if (worded) ...[
                      const SizedBox(width: 10),
                      Flexible(
                        child: Column(
                          mainAxisSize: MainAxisSize.min,
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: [
                            Text(
                              name,
                              maxLines: 1,
                              overflow: TextOverflow.ellipsis,
                              style: phoneText(
                                context,
                                size: 13,
                                weight: FontWeight.w500,
                              ),
                            ),
                            Text(
                              state,
                              maxLines: 1,
                              overflow: TextOverflow.ellipsis,
                              style: phoneText(
                                context,
                                size: 11,
                                color: t.textSecondary,
                              ),
                            ),
                          ],
                        ),
                      ),
                    ],
                  ],
                ),
              ),
            ),
          ),
          const SizedBox(width: 12),
          // A button is as wide as it's let on a phone: here, its words.
          IntrinsicWidth(
            child: ControlScale(
              size: ControlSize.touch,
              child: Button(
                label: 'New chat',
                icon: Icons.add,
                kind: ButtonKind.primary,
                onPressed: onNew,
              ),
            ),
          ),
        ],
      ),
    );
  }
}

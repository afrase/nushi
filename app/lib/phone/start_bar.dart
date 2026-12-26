import 'dart:async' show FutureOr;

import 'package:nushi/agents/agent_mark.dart';
import 'package:nushi/agents/agents.dart';
import 'package:nushi/controls/folder_button.dart';
import 'package:nushi/controls/settled.dart';
import 'package:nushi/controls/toast.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/phone/groups.dart';
import 'package:nushi/phone/ui.dart';
import 'package:nushi/theme/theme.dart';

/// Under New chat's lists, over the keyboard: which agent would start in
/// which folder, wherever those are scrolled to, and Start chat.
class StartBar extends StatelessWidget {
  const new({
    required this.agent,
    required this.folder,
    required this.starting,
    required this.onStart,
    super.key,
  });

  /// The agent, '' for none.
  final String agent;

  /// The folder's path, '' for none.
  final String folder;
  final bool starting;
  final FutureOr<void> Function() onStart;

  @override
  Widget build(BuildContext context) {
    final t = NushiTheme.of(context).t;
    final (name, parent) = folderParts(folder, scratch: folder.isEmpty);
    final small = phoneText(context, size: 14);
    final says = agent.isEmpty
        ? const SizedBox.shrink()
        : Row(
            children: [
              AgentMark(agent),
              const SizedBox(width: 8),
              Expanded(
                child: Text.rich(
                  TextSpan(
                    children: [
                      TextSpan(
                        text: folder.isEmpty
                            ? '${agentTitle(agent)}, no folder'
                            : '${agentTitle(agent)} in $name',
                        style: small,
                      ),
                      if (parent.isNotEmpty)
                        TextSpan(
                          text: '  $parent',
                          style: small.copyWith(color: t.textSecondary),
                        ),
                    ],
                  ),
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                ),
              ),
            ],
          );
    final start = Settled(
      child: PhoneButton(
        starting ? 'Starting…' : 'Start chat',
        primary: true,
        onTap: starting || agent.isEmpty ? null : onStart,
      ),
    );
    return DecoratedBox(
      decoration: BoxDecoration(
        border: Border(top: BorderSide(color: t.line)),
      ),
      child: PhoneColumn(
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            // Why it didn't start shows over the bar, not over Start chat.
            const Padding(
              padding: EdgeInsets.symmetric(horizontal: 8),
              child: SizedBox(height: 0, child: ToastAnchor()),
            ),
            Padding(
              padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 8),
              child: LayoutBuilder(
                // On one line on a phone's side, whose height is the lists'.
                builder: (context, box) =>
                    box.maxWidth / MediaQuery.textScalerOf(context).scale(1) >=
                            300 &&
                        MediaQuery.sizeOf(context).height < _short
                    ? Row(
                        spacing: 16,
                        children: [
                          Expanded(child: says),
                          IntrinsicWidth(child: start),
                        ],
                      )
                    : Column(
                        crossAxisAlignment: CrossAxisAlignment.stretch,
                        spacing: 8,
                        children: [says, start],
                      ),
              ),
            ),
          ],
        ),
      ),
    );
  }

  /// A phone on its side is less high than this.
  static const _short = 480.0;
}

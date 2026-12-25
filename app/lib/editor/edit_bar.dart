import 'dart:async';

import 'package:nushi/changes/diff_box.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart' show FileChange;
import 'package:nushi/theme/theme.dart';

// What an editor says over its text about the file it edits (ADR 0096):
// the Files pane's (EditBars) and the settings file's in Settings (ADR
// 0166) alike, so a conflict reads and looks the same in both.

/// One line over an editor's text: a dot when it needs you, what
/// happened, its links (each running until its Future ends, its error in
/// a toast), and a ✕ when it can be dismissed.
class EditBar extends StatelessWidget {
  const new({
    required this.text,
    required this.actions,
    super.key,
    this.tooltips = const {},
    this.dot,
    this.onDismiss,
  });

  final String text;
  final List<(String, FutureOr<void> Function())> actions;
  final Map<String, String> tooltips;
  final Color? dot;
  final VoidCallback? onDismiss;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    return Container(
      constraints: const BoxConstraints(minHeight: 30),
      padding: const EdgeInsets.fromLTRB(NushiTheme.gutter, 4, 8, 4),
      decoration: BoxDecoration(
        border: Border(bottom: BorderSide(color: t.line)),
      ),
      child: Row(
        spacing: 8,
        children: [
          if (dot case final color?)
            Container(
              width: 7,
              height: 7,
              decoration: BoxDecoration(color: color, shape: BoxShape.circle),
            ),
          Expanded(
            child: Wrap(
              spacing: 14,
              runSpacing: 2,
              crossAxisAlignment: WrapCrossAlignment.center,
              children: [
                Text(text, style: theme.ui(t.text, size: 12)),
                for (final (label, onTap) in actions)
                  LinkText(
                    label,
                    size: 12,
                    tooltip: tooltips[label] ?? '',
                    onTap: onTap,
                  ),
              ],
            ),
          ),
          if (onDismiss case final dismiss?)
            IconTap.line(
              LineIcon.close,
              size: 12,
              padding: 3,
              tooltip: 'Dismiss',
              onTap: dismiss,
            ),
        ],
      ),
    );
  }
}

/// Compare: the disk's [disk] text against [mine], read-only, in a
/// dialog titled with the file's [name]; [path] picks its highlighting.
void compareTexts(
  BuildContext context, {
  required String name,
  required String path,
  required String disk,
  required String mine,
}) => unawaited(
  showDialog<void>(
    context: context,
    builder: (context) => Dialog(
      child: SizedBox(
        width: 1000,
        height: 640,
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            Padding(
              padding: const EdgeInsets.fromLTRB(20, 16, 12, 10),
              child: Row(
                children: [
                  Expanded(
                    child: Text(
                      '$name: on disk and yours',
                      style: NushiTheme.of(context).ui(
                        NushiTheme.of(context).t.text,
                        size: 14,
                        weight: FontWeight.w600,
                      ),
                    ),
                  ),
                  IconTap.line(
                    LineIcon.close,
                    tooltip: 'Close',
                    onTap: () => Navigator.pop(context),
                  ),
                ],
              ),
            ),
            Expanded(
              child: DiffBox(
                FileChange(path: path, oldText: disk, newText: mine),
                fit: false,
              ),
            ),
          ],
        ),
      ),
    ),
  ),
);

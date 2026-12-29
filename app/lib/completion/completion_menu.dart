import 'dart:math';

import 'package:nushi/completion/completion_controller.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/theme/theme.dart';

/// The list's box: its rows, or "No suggestions", and the picked row's
/// description under them.
class CompletionMenu extends StatelessWidget {
  const new({
    required this.completions,
    required this.scroll,
    required this.rowHeight,
    required this.showKeys,
    super.key,
  });

  final CompletionController<CompletionChoice> completions;
  static const width = 430.0;
  static const iconWidth = 22.0;
  final bool showKeys;
  final ScrollController scroll;
  final double rowHeight;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final shown = completions.shown;
    final picked = completions.picked;
    if (shown.isEmpty) {
      return Container(
        key: const ValueKey('editor-completions'),
        width: width / 2,
        padding: const EdgeInsets.symmetric(horizontal: 13, vertical: 7),
        decoration: floatBox(t),
        child: Text('No suggestions', style: theme.ui(t.textMuted)),
      );
    }
    final about = shown[picked.clamp(0, shown.length - 1)].choice.description;
    final rows = min(shown.length, completions.shownRows);
    return Container(
      key: const ValueKey('editor-completions'),
      padding: const EdgeInsets.all(NushiTheme.menuPad),
      decoration: floatBox(t),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Flexible(
            child: SizedBox(
              height: rowHeight * rows,
              child: ListView.builder(
                controller: scroll,
                itemExtent: rowHeight,
                itemCount: shown.length,
                itemBuilder: (context, i) => MouseRegion(
                  onHover: (_) => completions.pick(i),
                  child: _Row(
                    ranked: shown[i],
                    selected: i == picked,
                    onTap: () => completions.accept(i),
                  ),
                ),
              ),
            ),
          ),
          if (about.isNotEmpty) ...[
            const Divider(height: 9),
            Padding(
              padding: const EdgeInsets.fromLTRB(8, 2, 8, 4),
              child: Text(
                about,
                key: const ValueKey('editor-completion-about'),
                maxLines: 3,
                overflow: TextOverflow.ellipsis,
                style: theme.ui(t.textSecondary, size: 12),
              ),
            ),
          ],
          if (showKeys)
            Padding(
              padding: const EdgeInsets.fromLTRB(8, 4, 8, 4),
              child: Wrap(
                spacing: 12,
                runSpacing: 4,
                children: [
                  for (final (key, label) in const [
                    ('↑↓', 'Move'),
                    ('Tab', 'Accept'),
                    ('Esc', 'Dismiss'),
                  ])
                    Row(
                      mainAxisSize: MainAxisSize.min,
                      spacing: 5,
                      children: [
                        KeyCap(key),
                        Text(label, style: theme.ui(t.textMuted, size: 12)),
                      ],
                    ),
                ],
              ),
            ),
        ],
      ),
    );
  }
}

/// Matching letters in the accent colour and detail at the end.
class _Row extends StatelessWidget {
  const new({
    required this.ranked,
    required this.selected,
    required this.onTap,
  });

  final CompletionMatch<CompletionChoice> ranked;
  final bool selected;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final c = ranked.choice;
    final hits = ranked.at.toSet();
    final plain = theme.code(t.text, size: 12);
    final lit = theme
        .code(t.accentInk, size: 12)
        .copyWith(fontWeight: FontWeight.w600);
    return Tap(
      onTap: onTap,
      selected: selected,
      // What Enter puts in, plain at a glance: the accent's tint, as the
      // open row's, where a list's keyboard place is a grey step.
      fill: selected ? t.accentSoft : null,
      radius: NushiTheme.inner(NushiTheme.panel, NushiTheme.menuPad),
      padding: const EdgeInsets.symmetric(horizontal: 8),
      child: LayoutBuilder(
        builder: (context, box) => Row(
          children: [
            if (c.kind case final kind?)
              SizedBox(
                width: CompletionMenu.iconWidth,
                child: Align(
                  alignment: Alignment.centerLeft,
                  child: Icon(
                    kind == CompletionKind.field
                        ? Icons.view_in_ar_outlined
                        : Icons.code,
                    size: 15,
                    color:
                        t
                            .syntax[kind == CompletionKind.field
                                ? Capture.field
                                : Capture.keyword]
                            ?.color ??
                        t.textMuted,
                  ),
                ),
              ),
            ConstrainedBox(
              // Keep the name whole where it fits; the detail gives way first.
              constraints: BoxConstraints(
                maxWidth: max(
                  0.0,
                  box.maxWidth -
                      (c.detail.isEmpty ? 0 : 44) -
                      (c.kind == null ? 0 : CompletionMenu.iconWidth),
                ),
              ),
              child: Text.rich(
                TextSpan(
                  children: [
                    for (var i = 0; i < c.label.length; i++)
                      TextSpan(
                        text: c.label[i],
                        style: hits.contains(i) ? lit : plain,
                      ),
                  ],
                ),
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
              ),
            ),
            if (c.detail.isNotEmpty) ...[
              const SizedBox(width: 12),
              Expanded(
                child: Text(
                  c.detail,
                  maxLines: 1,
                  softWrap: false,
                  overflow: TextOverflow.ellipsis,
                  textAlign: TextAlign.right,
                  style: theme.ui(t.textMuted, size: 12),
                ),
              ),
            ],
          ],
        ),
      ),
    );
  }
}

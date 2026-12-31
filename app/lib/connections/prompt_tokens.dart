import 'package:nushi/connections/prompt_box.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/settings/setting_info.dart';
import 'package:nushi/theme/theme.dart';

/// An estimate of the three templates shown here, not the whole request.
/// No model has been selected and no project or prompt is sent for counting.
class PromptTokens extends StatelessWidget {
  const new(
    this.daemon, {
    required this.standard,
    required this.fixed,
    required this.instructions,
    super.key,
  });

  final Daemon daemon;
  final String? standard;
  final String fixed;
  final String instructions;

  // A rough English-text estimate. Count code points, not UTF-16 units.
  static int _tokens(String text) => (text.trim().runes.length + 3) ~/ 4;

  @override
  Widget build(BuildContext context) {
    const id = 'deshi.prompt';
    final draft = PromptBox.draft(daemon, id);
    return ListenableBuilder(
      listenable: Listenable.merge([daemon.settingsFile, draft]),
      builder: (context, _) {
        final file = daemon.settingsFile.value;
        final fallback = standard;
        if (file == null ||
            fallback == null ||
            fallback.isEmpty ||
            fixed.isEmpty) {
          return const SizedBox.shrink();
        }
        final text = draft.value ?? jsonOrNull(file.values[id] ?? 'null');
        final system = _tokens(
          text is String && text.trim().isNotEmpty ? text : fallback,
        );
        final nushi = _tokens(fixed);
        final user = _tokens(instructions);
        final theme = NushiTheme.of(context);
        final t = theme.t;
        final parts = [
          ('System prompt', system, t.accent),
          ('Nushi’s instructions', nushi, t.subagentAccent),
          ('Your instructions', user, t.toolAccent),
        ];
        const detail =
            'About one token per four characters before template '
            'expansion. Excludes project files, tools and chat history. '
            'Counts vary by model and language.';
        return Tooltip(
          preferBelow: false,
          excludeFromSemantics: true,
          padding: const EdgeInsets.all(13),
          richMessage: WidgetSpan(
            child: SizedBox(
              width: 246,
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                mainAxisSize: MainAxisSize.min,
                spacing: 7,
                children: [
                  Text(
                    'Estimated input tokens',
                    style: theme.ui(t.text, weight: FontWeight.w600),
                  ),
                  ClipRRect(
                    borderRadius: BorderRadius.circular(3),
                    child: Row(
                      spacing: 2,
                      children: [
                        for (final (_, count, color) in parts)
                          if (count > 0)
                            Expanded(
                              flex: count,
                              child: Container(height: 6, color: color),
                            ),
                      ],
                    ),
                  ),
                  for (final (label, count, color) in parts)
                    Row(
                      spacing: 7,
                      children: [
                        Icon(Icons.circle, color: color, size: 8),
                        Expanded(
                          child: Text(
                            label,
                            style: theme.ui(t.textSecondary, size: 12),
                          ),
                        ),
                        Text('$count', style: theme.ui(t.text, size: 12)),
                      ],
                    ),
                  Text(detail, style: theme.ui(t.textMuted, size: 12)),
                ],
              ),
            ),
          ),
          child: Semantics(
            tooltip: [
              ...parts.map((p) => '${p.$1}: ${p.$2}'),
              detail,
            ].join('\n'),
            child: Builder(
              builder: (context) => Pressable(
                onTap: () => context
                    .findAncestorStateOfType<TooltipState>()!
                    .ensureTooltipVisible(),
                builder: (context, look) => Wrap(
                  crossAxisAlignment: WrapCrossAlignment.center,
                  spacing: 5,
                  children: [
                    Icon(
                      Icons.layers_outlined,
                      size: 15,
                      color: theme.t.textMuted,
                    ),
                    Text(
                      '≈ ${system + nushi + user} input tokens',
                      style: theme.ui(theme.t.textSecondary, size: 12),
                    ),
                    Icon(
                      Icons.keyboard_arrow_up,
                      size: 14,
                      color: theme.t.textMuted,
                    ),
                  ],
                ),
              ),
            ),
          ),
        );
      },
    );
  }
}

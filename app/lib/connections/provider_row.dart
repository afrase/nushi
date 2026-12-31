import 'package:nushi/agents/agent_mark.dart';
import 'package:nushi/connections/provider_checks.dart';
import 'package:nushi/connections/provider_kind.dart';
import 'package:nushi/controls/menu.dart';
import 'package:nushi/controls/skeleton.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/motion/motion.dart';
import 'package:nushi/text/plain_text.dart';
import 'package:nushi/theme/theme.dart';

/// The frame of every row on the Model providers page: a [mark] in a tile,
/// a [title] with [under] it, a [status] and what sits at the [end]. Where
/// the row is narrow the status goes under both, in every state, so a row
/// keeps its height as its state changes.
class ProviderFrame extends StatelessWidget {
  const new({
    required this.mark,
    required this.title,
    required this.under,
    super.key,
    this.status,
    this.end,
  });

  /// The width under which a status goes under the name.
  static const double narrow = 460;

  /// How far the words sit from the row's left edge.
  static const double indent = 14 + 30 + 12;

  final Widget mark;
  final Widget title;
  final Widget under;
  final Widget? status;
  final Widget? end;

  @override
  Widget build(BuildContext context) => LayoutBuilder(
    builder: (context, room) {
      final beside =
          room.maxWidth >= MediaQuery.textScalerOf(context).scale(narrow);
      return Padding(
        padding: const EdgeInsets.symmetric(vertical: 9, horizontal: 14),
        child: Row(
          children: [
            mark,
            const SizedBox(width: 12),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                mainAxisSize: MainAxisSize.min,
                children: [
                  title,
                  under,
                  if (!beside && status != null) ...[
                    const SizedBox(height: 4),
                    status!,
                  ],
                ],
              ),
            ),
            if (beside && status != null) ...[
              const SizedBox(width: 12),
              status!,
            ],
            if (end case final end?) ...[
              SizedBox(width: beside && status != null ? 14 : 8),
              end,
            ],
          ],
        ),
      );
    },
  );
}

/// A provider's mark in its tile: its vendor's own, or a plain server's.
class ProviderMark extends StatelessWidget {
  const new(this.kind, {super.key});

  static const size = 30.0;

  final ProviderKind kind;

  @override
  Widget build(BuildContext context) {
    final t = NushiTheme.of(context).t;
    return Container(
      width: size,
      height: size,
      alignment: Alignment.center,
      decoration: BoxDecoration(
        color: t.lifted,
        borderRadius: BorderRadius.circular(NushiTheme.control),
      ),
      child: switch (kind) {
        .openai => const AgentMark('codex', size: 16),
        .anthropic => const AgentMark('claude', size: 16),
        .gateway => Icon(Icons.dns_outlined, size: 16, color: t.textSecondary),
      },
    );
  }
}

/// A model provider: its mark and name, where it is and how many models it
/// has, how it is, and a ⋯ of [more]. Under one that isn't well, the
/// server's own words and what to do, which stay while it is asked again, and
/// [help].
class ProviderRow extends StatelessWidget {
  const new(
    this.provider, {
    required this.found,
    required this.checking,
    required this.more,
    required this.onEdit,
    super.key,
    this.help,
  });

  final Connection provider;
  final Found? found;
  final bool checking;
  final List<MenuEntry> more;
  final VoidCallback? onEdit;

  /// What helps, under the words that say what is wrong.
  final Widget? help;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final muted = theme.ui(t.textMuted, size: 12);
    final c = provider;
    // A server that gives no list now leaves the models it gave before.
    final models = found?.said?.models ?? c.models;
    final words = found?.words ?? '';
    final advice = found?.adviceFor(c) ?? '';
    // One thing to a screen reader, with its buttons in it.
    return Semantics(
      container: true,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          ProviderFrame(
            mark: ProviderMark(ProviderKind.of(c)),
            title: Text(
              c.name,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: theme.ui(t.text, weight: FontWeight.w500),
            ),
            // A long host gives way before the count.
            under: Row(
              mainAxisSize: MainAxisSize.min,
              children: [
                Flexible(
                  child: Text(
                    placeOf(c),
                    maxLines: 1,
                    overflow: TextOverflow.ellipsis,
                    style: muted,
                  ),
                ),
                if (models > 0)
                  Text(', ${counted(models, 'model')}', style: muted),
              ],
            ),
            status: _Status(
              key: ValueKey('provider-state-${c.name}'),
              checking ? null : found?.stateOf(c) ?? .notChecked,
            ),
            end: Row(
              mainAxisSize: MainAxisSize.min,
              spacing: 6,
              children: [
                if (!c.hasChatGpt())
                  Button(
                    key: ValueKey('provider-edit-${c.name}'),
                    icon: Icons.edit_outlined,
                    label: 'Edit',
                    onPressed: onEdit,
                  ),
                Menu(
                  key: ValueKey('provider-more-${c.name}'),
                  entries: more,
                  builder: (context, open) => Button(
                    label: '',
                    icon: Icons.more_horiz,
                    tooltip: 'More',
                    onPressed: open,
                  ),
                ),
              ],
            ),
          ),
          EaseSize(
            child: words.isEmpty && advice.isEmpty && help == null
                ? const SizedBox(width: double.infinity)
                : Padding(
                    padding: const EdgeInsets.only(
                      left: ProviderFrame.indent,
                      right: 14,
                      bottom: 10,
                    ),
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.stretch,
                      children: [
                        if (words.isNotEmpty)
                          Text(
                            words,
                            style: theme.ui(t.textSecondary, size: 12),
                          ),
                        if (advice.isNotEmpty) Text(advice, style: muted),
                        if (help case final help?)
                          Padding(
                            padding: const EdgeInsets.only(top: 6),
                            child: help,
                          ),
                      ],
                    ),
                  ),
          ),
        ],
      ),
    );
  }
}

/// Status is a label, not a third action. Null while checking.
class _Status extends StatelessWidget {
  const new(this.state, {super.key});

  final ProviderState? state;

  @override
  Widget build(BuildContext context) => NotePill(
    state?.words ?? 'Checking',
    tone: switch (state) {
      .connected => .done,
      .keyRefused || .cantConnect || .notWorking => .crashed,
      .noKey || .signInNeeded || .noModels || .busy => .needs,
      .notChecked || null => .muted,
    },
  );
}

/// A provider on its way, as the shape of its row.
class ProviderSkeleton extends StatelessWidget {
  const new({required this.width, super.key});

  /// How much of the row its name takes.
  final double width;

  @override
  Widget build(BuildContext context) => Shimmer(
    child: ProviderFrame(
      mark: const Skeleton.block(
        width: ProviderMark.size,
        height: ProviderMark.size,
        radius: NushiTheme.control,
      ),
      title: Skeleton.line(widthFactor: width),
      under: Skeleton.line(widthFactor: width + 0.2, size: 12),
      status: const Skeleton.line(width: 80, size: 12),
      end: const SizedBox(width: 26, height: 26),
    ),
  );
}

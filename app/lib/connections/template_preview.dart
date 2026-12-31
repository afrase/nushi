import 'package:nushi/controls/menu.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart'
    show PreviewDeshiPromptResponse;
import 'package:nushi/theme/theme.dart';

/// Both boxes use the same sample, including the completion labels.
typedef TemplateSample = ({bool plain, ValueChanged<bool> change});

/// Choose the example data for a single template or the whole first turn.
class TemplateSampleBar extends StatelessWidget {
  const new(this.sample, {this.extra, super.key});

  final Widget? extra;

  final TemplateSample sample;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    const git = 'macOS, Git repository';
    const plain = 'Linux, plain folder';
    return Wrap(
      spacing: 12,
      runSpacing: 6,
      crossAxisAlignment: WrapCrossAlignment.center,
      children: [
        MenuButton(
          label: sample.plain ? plain : git,
          entries: [
            for (final option in [git, plain])
              MenuEntry(
                option,
                checked: sample.plain == (option == plain),
                onPick: () => sample.change(option == plain),
              ),
          ],
        ),
        ?extra,
        Text(
          'Sample values only. Nothing is sent to a model.',
          style: theme.ui(t.textMuted, size: 12),
        ),
      ],
    );
  }
}

class PreviewButton extends StatelessWidget {
  const new({required this.open, required this.toggle, super.key});

  final bool open;
  final VoidCallback toggle;

  @override
  Widget build(BuildContext context) => Button(
    label: open ? 'Back to template' : 'Preview',
    icon: open ? Icons.code : Icons.visibility_outlined,
    kind: ButtonKind.quiet,
    onPressed: toggle,
  );
}

/// A preview replaces the editable box, not its controller or saved value.
/// Use a snapshot: don't execute a later change from disk automatically.
class TemplatePreview extends StatefulWidget {
  const new(
    this.daemon, {
    required this.source,
    required this.system,
    required this.sample,
    required this.lines,
    super.key,
  });

  final Daemon daemon;
  final String source;
  final bool system;
  final TemplateSample sample;
  final (int, int) lines;

  @override
  State<TemplatePreview> createState() => _TemplatePreviewState();
}

class _TemplatePreviewState extends State<TemplatePreview> {
  late final String _snapshot = widget.source;
  late Future<PreviewDeshiPromptResponse> _preview = _request();

  Future<PreviewDeshiPromptResponse> _request() => widget.daemon.deshiTemplate(
    _snapshot,
    system: widget.system,
    render: true,
    plain: widget.sample.plain,
  );

  @override
  void didUpdateWidget(TemplatePreview old) {
    super.didUpdateWidget(old);
    if (old.sample.plain != widget.sample.plain) _preview = _request();
  }

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      spacing: 10,
      children: [
        TemplateSampleBar(widget.sample),
        FutureBuilder(
          future: _preview,
          builder: (context, snapshot) {
            final answer = snapshot.data;
            final problem = snapshot.hasError
                ? errorText(snapshot.error!)
                : answer?.problem ?? '';
            final waiting = snapshot.connectionState != ConnectionState.done;
            final output = switch (answer?.result) {
              _ when widget.source != _snapshot =>
                'The template changed. Reopen the preview.',
              _ when waiting => 'Rendering preview…',
              _ when problem.isNotEmpty => problem,
              final String s when s.trim().isNotEmpty => s,
              _ => 'No text for this example.',
            };
            return TextFormField(
              key: ValueKey((_preview, waiting, widget.source != _snapshot)),
              initialValue: output,
              readOnly: true,
              minLines: widget.lines.$1,
              maxLines: widget.lines.$2,
              style: theme.code(problem.isEmpty ? t.text : t.crashed, size: 12),
              decoration: readOnlyBox(t),
            );
          },
        ),
      ],
    );
  }
}

/// A text box to read from: a fill and no edge.
InputDecoration readOnlyBox(Tokens t) => InputDecoration(
  filled: true,
  fillColor: t.codeBlock,
  hoverColor: Colors.transparent,
  border: OutlineInputBorder(
    borderRadius: BorderRadius.circular(NushiTheme.control),
    borderSide: BorderSide.none,
  ),
);

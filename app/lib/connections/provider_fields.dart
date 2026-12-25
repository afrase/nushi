import 'package:nushi/flutter_ui.dart';
import 'package:nushi/theme/theme.dart';

/// A field of a provider's form, in code type: off when [enabled] isn't, or
/// with no [text], where the [hint] says why. The hint goes once there is a
/// text, so a screen reader reads the [label] too. One that [takesFocus] has
/// the caret as it comes, also from the control that brought it (a TextField's
/// own autofocus leaves the keyboard on that, then on nothing).
class ProviderField extends StatefulWidget {
  const new(
    this.text,
    this.hint, {
    required this.label,
    required this.onSubmitted,
    super.key,
    this.enabled = true,
    this.secret = false,
    this.takesFocus = false,
  });

  final TextEditingController? text;
  final String hint;
  final String label;
  final VoidCallback onSubmitted;
  final bool enabled;
  final bool secret;
  final bool takesFocus;

  @override
  State<ProviderField> createState() => _ProviderFieldState();
}

class _ProviderFieldState extends State<ProviderField> {
  final _focus = FocusNode();

  @override
  void initState() {
    super.initState();
    if (widget.takesFocus) {
      WidgetsBinding.instance.addPostFrameCallback((_) {
        if (mounted) _focus.requestFocus();
      });
    }
  }

  @override
  void dispose() {
    _focus.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    return Semantics(
      label: widget.label,
      child: TextField(
        controller: widget.text,
        focusNode: _focus,
        obscureText: widget.secret,
        enabled: widget.enabled && widget.text != null,
        style: theme.code(theme.t.text, size: 12),
        decoration: InputDecoration(hintText: widget.hint, isDense: true),
        onSubmitted: (_) => widget.onSubmitted(),
      ),
    );
  }
}

/// How wide the labels of a provider's form are.
const _labels = 80.0;

/// A line of a provider's form: its [label], and what it sets.
class FormRow extends StatelessWidget {
  const new(this.label, this.child, {super.key});

  final String label;
  final Widget child;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    return Padding(
      padding: const EdgeInsets.only(top: 8),
      child: Row(
        children: [
          SizedBox(
            width: _labels,
            child: Text(label, style: theme.ui(theme.t.textSecondary)),
          ),
          Expanded(child: child),
        ],
      ),
    );
  }
}

/// What a line of a provider's form is for, under it, or what it [warns] of.
class FormNote extends StatelessWidget {
  const new(this.words, {super.key, this.warns = false});

  final String words;
  final bool warns;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    return Padding(
      padding: const EdgeInsets.only(top: 4, left: _labels),
      child: Text(
        words,
        style: theme.ui(warns ? t.needs : t.textMuted, size: 12),
      ),
    );
  }
}

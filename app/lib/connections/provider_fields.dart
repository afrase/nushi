import 'package:fixnum/fixnum.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/theme/theme.dart';

/// A field of a provider's form, in code type: off when [enabled] isn't, or
/// with no [text], where the [hint] says why. One that [takesFocus] has the
/// caret as it comes, also from the control that brought it (a TextField's
/// own autofocus leaves the keyboard on that, then on nothing).
class ProviderField extends StatefulWidget {
  const new(
    this.text,
    this.hint, {
    required this.onSubmitted,
    super.key,
    this.enabled = true,
    this.secret = false,
    this.takesFocus = false,
  });

  final TextEditingController? text;
  final String hint;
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
    return TextField(
      controller: widget.text,
      focusNode: _focus,
      obscureText: widget.secret,
      enabled: widget.enabled && widget.text != null,
      style: theme.code(theme.t.text, size: 12),
      decoration: InputDecoration(hintText: widget.hint, isDense: true),
      onSubmitted: (_) => widget.onSubmitted(),
    );
  }
}

/// A typed count of tokens: 200000, "200,000" or nothing (0); null for
/// anything else.
int? _tokens(String text) {
  final digits = text.replaceAll(RegExp(r'[\s,_]'), '');
  return digits.isEmpty ? 0 : int.tryParse(digits);
}

/// A model's id, window and longest reply, as typed.
class TypedFields {
  new([TypedModel? m])
    : id = TextEditingController(text: m?.id),
      window = TextEditingController(text: _shown(m?.window)),
      reply = TextEditingController(text: _shown(m?.output));

  static String _shown(Int64? n) => n == null || n == 0 ? '' : '$n';

  final TextEditingController id;
  final TextEditingController window;
  final TextEditingController reply;

  /// Whether its sizes are numbers, or nothing.
  bool get readable =>
      _tokens(window.text) != null && _tokens(reply.text) != null;

  /// The model they name, once [readable]; null without an id.
  TypedModel? get model => id.text.trim().isEmpty
      ? null
      : TypedModel(
          id: id.text.trim(),
          window: Int64(_tokens(window.text)!),
          output: Int64(_tokens(reply.text)!),
        );

  void dispose() {
    id.dispose();
    window.dispose();
    reply.dispose();
  }
}

/// [fields] on one line, or where that is too narrow the id over its
/// numbers.
class TypedModelRow extends StatelessWidget {
  const new(
    this.fields, {
    required this.enabled,
    required this.onRemove,
    required this.onSubmitted,
    super.key,
  });

  final TypedFields fields;
  final bool enabled;
  final VoidCallback onRemove;
  final VoidCallback onSubmitted;

  @override
  Widget build(BuildContext context) => LayoutBuilder(
    builder: (context, room) {
      Widget field(
        TextEditingController text,
        String hint, {
        bool takesFocus = false,
      }) => Expanded(
        child: ProviderField(
          text,
          hint,
          enabled: enabled,
          takesFocus: takesFocus,
          onSubmitted: onSubmitted,
        ),
      );
      final id = field(
        fields.id,
        'Model id',
        takesFocus: fields.id.text.isEmpty,
      );
      final numbers = [
        field(fields.window, 'Window'),
        field(fields.reply, 'Longest reply'),
      ];
      final remove = IconTap(
        Icons.close,
        tooltip: 'Remove',
        size: 14,
        onTap: enabled ? onRemove : null,
      );
      if (room.maxWidth >= 420) {
        return Row(spacing: 6, children: [id, ...numbers, remove]);
      }
      return Column(
        spacing: 6,
        children: [
          Row(spacing: 6, children: [id, remove]),
          Row(spacing: 6, children: numbers),
        ],
      );
    },
  );
}

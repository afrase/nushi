import 'package:fixnum/fixnum.dart';
import 'package:nushi/actions/palette.dart';
import 'package:nushi/connections/api_field.dart';
import 'package:nushi/connections/provider_fields.dart';
import 'package:nushi/controls/picker.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/theme/theme.dart';

/// A typed count of tokens: 200000, "200,000" or nothing (0); null for
/// anything else.
int? _tokens(String text) {
  final digits = text.replaceAll(RegExp(r'[\s,_]'), '');
  return digits.isEmpty ? 0 : int.tryParse(digits);
}

/// What the form has of one model: its id, its API, its window and its longest
/// reply. [byHand] is one whose id is typed here: its field stays one.
class ModelFields {
  new(TypedModel m)
    : byHand = false,
      api = m.api,
      id = TextEditingController(text: m.id),
      window = TextEditingController(text: _shown(m.window)),
      reply = TextEditingController(text: _shown(m.output));

  new byHand()
    : byHand = true,
      api = '',
      id = TextEditingController(),
      window = TextEditingController(),
      reply = TextEditingController();

  static String _shown(Int64 n) => n == 0 ? '' : '$n';

  final bool byHand;
  final TextEditingController id;
  final TextEditingController window;
  final TextEditingController reply;
  String api;

  /// Whether its sizes are numbers, or nothing.
  bool get readable =>
      _tokens(window.text) != null && _tokens(reply.text) != null;

  /// Whether something is set for it.
  bool get _set =>
      [api, window.text, reply.text].any((s) => s.trim().isNotEmpty);

  /// The model they name, once [readable]; null without an id.
  TypedModel? get model => id.text.trim().isEmpty
      ? null
      : TypedModel(
          id: id.text.trim(),
          api: api,
          window: Int64(_tokens(window.text)!),
          output: Int64(_tokens(reply.text)!),
        );

  void dispose() {
    id.dispose();
    window.dispose();
    reply.dispose();
  }
}

/// What is wrong with [models] as typed, or null.
String? wrongWith(List<ModelFields> models) {
  if (!models.every((m) => m.readable)) {
    return 'Use token counts such as 200000 for Window and Longest reply, '
        'or leave them blank.';
  }
  if (models.any((m) => m.model == null && m._set)) {
    return 'A model has no id. Type it, or remove the model.';
  }
  final ids = <String>{};
  for (final m in models) {
    final id = m.id.text.trim();
    if (id.isNotEmpty && !ids.add(id)) return '$id is there twice.';
  }
  return null;
}

/// Asks for one of [listed] in the app's picker, with search.
Future<ListedModel?> _pickModel(
  BuildContext context,
  List<ListedModel> listed,
) => showDialog<ListedModel>(
  context: context,
  builder: (context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    return PickBox<ListedModel>(
      rows: listed,
      rank: (rows, query) => [
        for (final m in rows)
          if (matchesWords('${m.name} ${m.id}', query)) m,
      ],
      hint: 'Choose a model',
      empty: 'Nothing matches',
      row: (context, m) => TitleThenDetail(
        m.name,
        m.name == m.id ? '' : m.id,
        titleStyle: theme.ui(t.text),
        detailStyle: theme.code(t.textMuted, size: 12),
      ),
    );
  },
);

/// What the form sets for single [models] of the provider [of], null while it
/// is being added: one is chosen from those the provider lists, or typed. [api]
/// is the provider's, null with a daemon that lets nobody choose. [moved]: its
/// address is another by now. [listing]: it is being asked for its models.
/// [unlisted]: its last answer didn't say which it has. Every change of
/// [models] goes through [onChange], the form's setState.
class ModelSettings extends StatelessWidget {
  const new(
    this.models, {
    required this.of,
    required this.api,
    required this.moved,
    required this.listing,
    required this.unlisted,
    required this.enabled,
    required this.onChange,
    required this.onSubmitted,
    super.key,
  });

  final List<ModelFields> models;
  final Connection? of;
  final String? api;
  final bool moved;
  final bool listing;
  final bool unlisted;
  final bool enabled;
  final void Function(VoidCallback change) onChange;
  final VoidCallback onSubmitted;

  List<ListedModel> get _listed => of?.listed ?? const [];

  /// Those of the provider that have no row yet.
  List<ListedModel> get _left {
    final there = {for (final m in models) m.id.text.trim()};
    return [
      for (final m in _listed)
        if (!there.contains(m.id)) m,
    ];
  }

  /// Why none can be chosen now, or null.
  String? get _noChoice => switch (_listed) {
    _ when moved => 'This address’s models come once it is saved.',
    [] when listing => 'The provider is being asked for its models.',
    [] when unlisted =>
      'Its models couldn’t be listed. The provider’s row says why.',
    [] => 'The provider lists no models.',
    _ when _left.isEmpty => 'All its models are here.',
    _ => null,
  };

  Future<void> _choose(BuildContext context) async {
    final m = await _pickModel(context, _left);
    if (m == null || !context.mounted) return;
    onChange(() => models.add(ModelFields(TypedModel(id: m.id))));
  }

  void _remove(ModelFields m) {
    onChange(() => models.remove(m));
    // Its fields let go of them with this frame.
    WidgetsBinding.instance.addPostFrameCallback((_) => m.dispose());
  }

  @override
  Widget build(BuildContext context) {
    final choice = _noChoice;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        FormRow(
          'Models',
          Wrap(
            spacing: 6,
            runSpacing: 6,
            children: [
              if (api != null && of != null)
                Button(
                  label: 'Choose a model',
                  tooltip: choice ?? '',
                  onPressed: enabled && choice == null
                      ? () => _choose(context)
                      : null,
                ),
              Button(
                label: 'Add an id',
                icon: Icons.add,
                onPressed: enabled
                    ? () => onChange(() => models.add(ModelFields.byHand()))
                    : null,
              ),
            ],
          ),
        ),
        FormNote(
          api == null
              ? 'The server lists them. Add the id of one it leaves out.'
              : of == null
              ? 'The provider lists its models once it is added. Add the id '
                    'of one it leaves out.'
              : 'Set the API or the sizes of single models, or add the id of '
                    'one the provider doesn’t list.',
        ),
        for (final m in models)
          FormRow(
            '',
            ModelRow(
              m,
              key: ObjectKey(m),
              name: _listed.where((l) => l.id == m.id.text).firstOrNull?.name,
              provider: api,
              enabled: enabled,
              onApi: (api) => onChange(() => m.api = api),
              onRemove: () => _remove(m),
              onSubmitted: onSubmitted,
            ),
          ),
        if (models.isNotEmpty)
          const FormNote(
            'Window and longest reply in tokens, if you know them.',
          ),
      ],
    );
  }
}

/// One of the form's [model]s: its name where the provider lists it ([name]),
/// else its id's field, then its API ([provider] the provider's, null where the
/// daemon knows none), its window and its longest reply. Too narrow for one
/// line, the model is over the rest, and narrower still the API over the sizes.
class ModelRow extends StatelessWidget {
  const new(
    this.model, {
    required this.name,
    required this.provider,
    required this.enabled,
    required this.onApi,
    required this.onRemove,
    required this.onSubmitted,
    super.key,
  });

  final ModelFields model;
  final String? name;
  final String? provider;
  final bool enabled;
  final ValueChanged<String> onApi;
  final VoidCallback onRemove;
  final VoidCallback onSubmitted;

  /// The least widths for one line, and for the API beside the sizes.
  static const _oneLine = 560.0;
  static const _twoLines = 400.0;

  @override
  Widget build(BuildContext context) => LayoutBuilder(
    builder: (context, room) => ListenableBuilder(
      listenable: model.id, // its name for a screen reader
      builder: (context, _) => _row(context, room.maxWidth),
    ),
  );

  Widget _row(BuildContext context, double width) {
    final theme = NushiTheme.of(context);
    final typed = model.id.text.trim();
    final of = name ?? (typed.isEmpty ? 'this model' : typed);
    Widget field(TextEditingController text, String hint) => ProviderField(
      text,
      hint,
      label: text == model.id ? hint : '$hint of $of',
      enabled: enabled,
      takesFocus: text == model.id && text.text.isEmpty,
      onSubmitted: onSubmitted,
    );
    final id = switch (name) {
      final name? when !model.byHand => tooltip(
        context,
        model.id.text,
        Text(
          name,
          maxLines: 1,
          overflow: TextOverflow.ellipsis,
          style: theme.ui(theme.t.text),
        ),
      ),
      _ => field(model.id, 'Model id'),
    };
    final api = switch (provider) {
      final provider? => ApiField(
        model.api,
        provider: provider,
        of: of,
        onPick: enabled ? onApi : null,
      ),
      null => null,
    };
    final sizes = [
      Expanded(child: field(model.window, 'Window')),
      Expanded(child: field(model.reply, 'Longest reply')),
    ];
    final remove = IconTap(
      Icons.close,
      tooltip: 'Remove $of',
      size: 14,
      onTap: enabled ? onRemove : null,
    );
    bool fits(double least) =>
        width >= MediaQuery.textScalerOf(context).scale(least);
    if (fits(_oneLine)) {
      return Row(
        spacing: 6,
        children: [
          Expanded(flex: 2, child: id),
          ?api,
          ...sizes,
          remove,
        ],
      );
    }
    final beside = fits(_twoLines);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      spacing: 6,
      children: [
        Row(
          spacing: 6,
          children: [
            Expanded(child: id),
            remove,
          ],
        ),
        if (!beside) ?api,
        Row(spacing: 6, children: [if (beside) ?api, ...sizes]),
        const SizedBox.shrink(), // more room before the next model
      ],
    );
  }
}

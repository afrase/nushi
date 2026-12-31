import 'dart:convert';

import 'package:nushi/connections/api_field.dart';
import 'package:nushi/connections/model_settings.dart';
import 'package:nushi/connections/provider_fields.dart';
import 'package:nushi/connections/provider_kind.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.connect.client.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/motion/disclosure.dart';
import 'package:nushi/settings/account_rows.dart';
import 'package:nushi/theme/theme.dart';

/// The form that adds a model provider of [kind], or changes [from], whose
/// name stays. The key source decides which field is shown and sent.
class ConnectionForm extends StatefulWidget {
  const new({
    required this.kind,
    required this.client,
    required this.taken,
    required this.onSaving,
    required this.onSaved,
    required this.onRefused,
    super.key,
    this.apis = true,
    this.listing = false,
    this.unlisted = false,
    this.from,
    this.onBack,
    this.onCancel,
  });

  final ProviderKind kind;
  final NushiServiceClient client;

  /// As last listed; its models may come while the form is open.
  final Connection? from;

  /// Whether the daemon lets the user choose APIs (`deshiApisApi`), and
  /// [from] says what was chosen.
  final bool apis;

  /// Whether [from] is being asked for its models.
  final bool listing;

  /// Whether its last answer didn't say which it has.
  final bool unlisted;

  /// The names there are.
  final Set<String> taken;

  /// Before a save, with the name it is of.
  final void Function(String name) onSaving;
  final Future<void> Function(Connection) onSaved;

  /// After a save that was refused: some of it may be saved all the same,
  /// as the key store is asked last.
  final Future<void> Function(String name) onRefused;

  /// To the choice of what to add.
  final VoidCallback? onBack;
  final VoidCallback? onCancel;

  @override
  State<ConnectionForm> createState() => _ConnectionFormState();
}

class _ConnectionFormState extends State<ConnectionForm> {
  /// Which a refused save may have changed.
  Connection? get _from => widget.from;
  final _key = TextEditingController();
  late final _variable = TextEditingController(text: _from?.keyEnv);
  late final _address = TextEditingController(
    text: _gateway ? _from?.baseUrl : widget.kind.address,
  )..addListener(_typed);
  late final _name = TextEditingController(text: _from?.name);
  late String _api = _from?.api ?? '';
  late final List<ModelFields> _models = [
    for (final m in _from?.typed ?? const <TypedModel>[]) ModelFields(m),
  ];
  late bool _fromVariable = _variable.text.trim().isNotEmpty;
  bool _busy = false;
  bool _more = false;
  String? _error;

  /// What the list says anew of the provider while the form is open. A
  /// restarted daemon may say which APIs were chosen, and a server's list that
  /// is gone leaves models that only the user has said something of: with no
  /// row they would be deleted by the next save.
  @override
  void didUpdateWidget(ConnectionForm old) {
    super.didUpdateWidget(old);
    final from = widget.from;
    if (from == null || identical(from, old.from)) return;
    final chosen = widget.apis && !old.apis;
    if (chosen) _api = from.api;
    final had = {for (final m in old.from?.typed ?? const <TypedModel>[]) m.id};
    for (final m in from.typed) {
      final row = _models.where((r) => r.id.text.trim() == m.id).firstOrNull;
      if (row == null && !had.contains(m.id)) _models.add(ModelFields(m));
      if (chosen) row?.api = m.api;
    }
  }

  /// The name hint and the warnings follow the address.
  void _typed() => setState(() {});

  @override
  void dispose() {
    for (final c in [_key, _variable, _address, _name]) {
      c.dispose();
    }
    for (final m in _models) {
      m.dispose();
    }
    super.dispose();
  }

  bool get _gateway => widget.kind == .gateway;

  /// Whether the stored key and the headers were for another server.
  bool get _moved => switch (_from) {
    final c? => originOf(serverOf(c)) != originOf(_address.text),
    null => false,
  };

  bool get _keepsKey => (_from?.hasKey ?? false) && !_moved;

  /// What is wrong with the form, or null.
  String? _check() {
    if (_gateway && _address.text.trim().isEmpty) {
      return 'Type the server’s address first';
    }
    if (!_gateway && !_fromVariable && !_keepsKey && _key.text.trim().isEmpty) {
      return 'Paste a key or choose Variable first';
    }
    if (_fromVariable && _variable.text.trim().isEmpty) {
      return 'Enter the variable name first';
    }
    final problem = wrongWith(_models);
    if (problem != null) _more = true;
    return problem;
  }

  Future<void> _save() async {
    if (_busy) return; // Return again while it saves
    if (_check() case final wrong?) {
      setState(() => _error = wrong);
      return;
    }
    setState(() {
      _busy = true;
      _error = null;
    });
    final typed = _name.text.trim();
    final name = typed.isEmpty ? nameFor(_address.text, widget.taken) : typed;
    widget.onSaving(name);
    try {
      final r = await widget.client.saveConnection(
        SaveConnectionRequest(
          add: _from == null,
          choosesApis: widget.apis,
          key: _fromVariable ? null : utf8.encode(_key.text.trim()),
          connection: Connection(
            name: name,
            api: widget.apis ? _api : 'messages', // all an older one knows
            baseUrl: _address.text.trim(),
            keyEnv: _fromVariable ? _variable.text.trim() : '',
            typed: [for (final m in _models) ?m.model],
          ),
        ),
      );
      _key.clear();
      await widget.onSaved(r.connection);
    } on Object catch (e) {
      if (mounted) setState(() => _error = errorText(e));
      await widget.onRefused(name);
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final muted = theme.ui(t.textMuted, size: 12);
    final from = _from;

    Widget field(
      TextEditingController? text,
      String hint, {
      required String label,
      bool secret = false,
      bool takesFocus = false,
    }) => ProviderField(
      text,
      hint,
      label: label,
      enabled: !_busy,
      secret: secret,
      takesFocus: takesFocus,
      onSubmitted: _save,
    );

    final key = [
      FormRow(
        'API key',
        KeySource(
          variable: _fromVariable,
          onPick: _busy
              ? null
              : (value) => setState(() {
                  _fromVariable = value;
                  _error = null;
                }),
          field: _fromVariable
              ? field(
                  _variable,
                  widget.kind.variable,
                  label: 'Variable',
                  takesFocus: true,
                )
              : field(
                  _key,
                  _keepsKey
                      ? 'Stored, paste another to replace it'
                      : _gateway
                      ? 'Paste your key, if it needs one'
                      : 'Paste your key',
                  label: 'Key',
                  secret: true,
                  takesFocus: !_gateway || from != null,
                ),
        ),
      ),
      FormNote(
        _fromVariable
            ? 'Deshi reads this variable from your login shell. '
                  'Commands it runs can read it too.'
            : tokenKept,
      ),
      if (_moved && from!.hasKey && !_fromVariable)
        FormNote(
          'The stored key was for ${serverOf(from)}. Paste the one for '
          'this server.',
          warns: true,
        ),
    ];
    final address = [
      FormRow(
        'Address',
        field(
          _address,
          'https://gateway.example.com',
          label: 'Address',
          takesFocus: from == null,
        ),
      ),
      if (Uri.tryParse(_address.text.trim())?.scheme == 'http')
        const FormNote(
          'HTTP sends your chats and any key to this server without '
          'encryption.',
          warns: true,
        ),
      if (_moved && from!.headers)
        FormNote(
          'The extra headers in connections.json were for '
          '${serverOf(from)} and will be removed.',
          warns: true,
        ),
    ];
    final options = [
      if (from == null)
        FormRow(
          'Name',
          field(_name, nameFor(_address.text, widget.taken), label: 'Name'),
        ),
      if (widget.apis) ...[
        FormRow(
          'API',
          Align(
            alignment: AlignmentDirectional.centerStart,
            child: ApiField(
              _api,
              onPick: _busy ? null : (api) => setState(() => _api = api),
            ),
          ),
          help:
              'Automatic uses the model list, past results and the public '
              'catalog. With no hints, Deshi tries Responses first, then '
              'Messages and Chat Completions if the server rejects the API. '
              'Choose an API if replies lack thinking or effort has no effect.',
        ),
      ],
      ModelSettings(
        _models,
        of: from,
        // A model without a choice of its own goes by this one.
        api: widget.apis ? _api : null,
        moved: _moved,
        listing: widget.listing,
        unlisted: widget.unlisted,
        enabled: !_busy,
        onChange: setState,
        onSubmitted: _save,
      ),
    ];

    return Padding(
      padding: const EdgeInsets.all(14),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          if (from == null)
            Text(
              _gateway
                  ? 'Add a gateway or other server'
                  : 'Add ${widget.kind.title}',
              style: theme.ui(t.text, weight: FontWeight.w600),
            ),
          if (!_gateway)
            Text('Your key goes to ${widget.kind.address}.', style: muted),
          if (_gateway) ...address,
          ...key,
          if (from == null) ...[
            const SizedBox(height: 8),
            Align(
              alignment: AlignmentDirectional.centerStart,
              child: Semantics(
                expanded: _more,
                child: Tap(
                  onTap: () => setState(() => _more = !_more),
                  padding: const EdgeInsets.fromLTRB(0, 5, 8, 5),
                  child: Row(
                    mainAxisSize: MainAxisSize.min,
                    spacing: 6,
                    children: [
                      TurnChevron(open: _more, color: t.textSecondary),
                      Text('More options', style: theme.ui(t.textSecondary)),
                    ],
                  ),
                ),
              ),
            ),
          ],
          if (from == null)
            Disclosure(
              open: _more,
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: options,
              ),
            )
          else
            ...options,
          if (_error case final e?)
            Padding(
              padding: const EdgeInsets.only(top: 8),
              child: Text(e, style: theme.ui(t.crashed, size: 12)),
            ),
          const SizedBox(height: 10),
          Row(
            spacing: 6,
            children: [
              if (widget.onBack case final back?)
                Button(label: 'Back', onPressed: _busy ? null : back),
              const Spacer(),
              if (widget.onCancel case final cancel?)
                Button(label: 'Cancel', onPressed: _busy ? null : cancel),
              Button(
                label: from == null ? 'Add' : 'Save',
                runningLabel: from == null ? 'Adding…' : 'Saving…',
                running: _busy,
                kind: ButtonKind.primary,
                onPressed: _busy ? null : _save,
              ),
            ],
          ),
        ],
      ),
    );
  }
}

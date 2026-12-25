import 'dart:convert';

import 'package:nushi/connections/provider_choices.dart';
import 'package:nushi/connections/provider_fields.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.connect.client.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/motion/disclosure.dart';
import 'package:nushi/settings/account_rows.dart';
import 'package:nushi/theme/theme.dart';

/// The API's own vendor, where an empty address goes.
const _vendor = 'https://api.anthropic.com';

/// The address of [c]'s server, its vendor's own said in full.
String serverOf(Connection c) => c.baseUrl.isEmpty ? _vendor : c.baseUrl;

/// The scheme, host and port of [address], which a key is kept for; the
/// vendor's for an empty one.
String _origin(String address) {
  final u = Uri.tryParse(address.trim().isEmpty ? _vendor : address.trim());
  return u == null ? '' : '${u.scheme}://${u.host}:${u.port}';
}

/// A name for a connection to [address] that none of [taken] has: its host,
/// or the vendor's name.
String nameFor(String address, Set<String> taken) {
  final host = (Uri.tryParse(address.trim())?.host ?? '')
      .replaceAll(RegExp('[^A-Za-z0-9.-]'), '')
      .replaceFirst(RegExp('^[^A-Za-z0-9]+'), '');
  final cut = host.length > 60 ? host.substring(0, 60) : host;
  final base = address.trim().isEmpty
      ? 'anthropic'
      : cut.isEmpty
      ? 'server'
      : cut;
  var name = base;
  for (var n = 2; taken.contains(name); n++) {
    name = '$base-$n';
  }
  return name;
}

/// The form that adds a model provider of [kind], or changes [from], whose
/// name stays. It asks only for what the kind needs: a key, and a gateway's
/// address. What few need is folded under More options, open from the start
/// when some of it is set: a variable that has the key, a name, the models
/// the server leaves out.
class ConnectionForm extends StatefulWidget {
  const new({
    required this.kind,
    required this.client,
    required this.taken,
    required this.onSaving,
    required this.onSaved,
    required this.onRefused,
    super.key,
    this.from,
    this.onBack,
    this.onCancel,
  });

  final ProviderKind kind;
  final NushiServiceClient client;
  final Connection? from;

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
  /// As last listed, which a refused save may have changed.
  Connection? get _from => widget.from;
  final _key = TextEditingController();
  late final _variable = TextEditingController(text: _from?.keyEnv)
    ..addListener(_typed);
  late final _address = TextEditingController(text: _from?.baseUrl)
    ..addListener(_typed);
  late final _name = TextEditingController(text: _from?.name);
  late final List<TypedFields> _models = [
    for (final m in _from?.typed ?? const <TypedModel>[]) TypedFields(m),
  ];
  late bool _more = _fromVariable || _models.isNotEmpty;
  bool _busy = false;
  String? _error;

  /// The address and the variable as last drawn: the name's hint, the key's
  /// field and the warnings go by them.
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

  /// Whether the key is a variable's, not one pasted here.
  bool get _fromVariable => _variable.text.trim().isNotEmpty;

  /// Whether the stored key and the headers were for another server.
  bool get _moved => switch (_from) {
    final c? => _origin(c.baseUrl) != _origin(_address.text),
    null => false,
  };

  bool get _keepsKey => (_from?.hasKey ?? false) && !_moved;

  /// What is wrong with the form, or null.
  String? _check() {
    if (_gateway && _address.text.trim().isEmpty) {
      return 'Type the server’s address first';
    }
    if (!_gateway && !_fromVariable && !_keepsKey && _key.text.trim().isEmpty) {
      return 'Paste a key first';
    }
    if (!_models.every((m) => m.readable)) {
      _more = true; // where they are
      return 'A window and a longest reply are numbers of tokens, '
          'such as 200000';
    }
    return null;
  }

  void _remove(TypedFields m) {
    setState(() => _models.remove(m));
    // Its fields let go of them with this frame.
    WidgetsBinding.instance.addPostFrameCallback((_) => m.dispose());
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
          key: _fromVariable ? null : utf8.encode(_key.text.trim()),
          connection: Connection(
            name: name,
            api: _from?.api ?? 'messages',
            baseUrl: _address.text.trim(),
            keyEnv: _variable.text.trim(),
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

    Widget row(String label, Widget field) => Padding(
      padding: const EdgeInsets.only(top: 8),
      child: Row(
        children: [
          SizedBox(
            width: 80,
            child: Text(label, style: theme.ui(t.textSecondary)),
          ),
          Expanded(child: field),
        ],
      ),
    );
    Widget under(String words, {bool warns = false}) => Padding(
      padding: const EdgeInsets.only(top: 4, left: 80),
      child: Text(words, style: warns ? theme.ui(t.needs, size: 12) : muted),
    );
    Widget field(
      TextEditingController? text,
      String hint, {
      bool secret = false,
      bool takesFocus = false,
    }) => ProviderField(
      text,
      hint,
      enabled: !_busy,
      secret: secret,
      takesFocus: takesFocus,
      onSubmitted: _save,
    );

    final variable = _variable.text.trim();
    final key = [
      row(
        'Key',
        _fromVariable
            ? field(null, 'Read from $variable')
            : field(
                _key,
                _keepsKey
                    ? 'Stored, paste another to replace it'
                    : _gateway
                    ? 'Paste your key, if it needs one'
                    : 'Paste your key',
                secret: true,
                takesFocus: !_gateway || from != null,
              ),
      ),
      under(
        _fromVariable
            ? 'To paste a key instead, clear the variable under More options.'
            : tokenKept,
      ),
      if (_moved && from!.hasKey && !_fromVariable)
        under(
          'The stored key was for ${serverOf(from)}. Paste the one for '
          'this server.',
          warns: true,
        ),
    ];
    final address = [
      row(
        'Address',
        field(
          _address,
          'https://gateway.example.com',
          takesFocus: from == null,
        ),
      ),
      under('The base URL the gateway gave you.'),
      if (Uri.tryParse(_address.text.trim())?.scheme == 'http')
        under(
          'Plain http: your key and your chats go to this server '
          'unencrypted.',
          warns: true,
        ),
      if (_moved && from!.headers)
        under(
          'The extra headers in connections.json were for '
          '${serverOf(from)} and will be removed.',
          warns: true,
        ),
    ];
    final more = [
      row(
        'Variable',
        field(
          _variable,
          'ANTHROPIC_API_KEY',
          takesFocus: _from?.keyEnv.isNotEmpty ?? false,
        ),
      ),
      under(
        'The name of an environment variable that has the key. It is read '
        'from your login shell’s environment. The commands Deshi runs have '
        'it too.',
      ),
      if (from == null)
        row('Name', field(_name, nameFor(_address.text, widget.taken))),
      row(
        'Models',
        Row(
          children: [
            Expanded(
              child: Text(
                'The server lists them. Add the id of one it leaves out.',
                style: muted,
              ),
            ),
            const SizedBox(width: 8),
            Button(
              label: 'Add an id',
              icon: Icons.add,
              onPressed: _busy
                  ? null
                  : () => setState(() => _models.add(TypedFields())),
            ),
          ],
        ),
      ),
      for (final m in _models)
        row(
          '',
          TypedModelRow(
            m,
            key: ObjectKey(m),
            enabled: !_busy,
            onRemove: () => _remove(m),
            onSubmitted: _save,
          ),
        ),
      if (_models.isNotEmpty)
        under('Window and longest reply in tokens, if you know them.'),
    ];

    return Padding(
      padding: const EdgeInsets.all(14),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Text(
            from != null
                ? 'Change ${from.name}'
                : _gateway
                ? 'Add a gateway or other server'
                : 'Add Anthropic',
            style: theme.ui(t.text, weight: FontWeight.w600),
          ),
          Text(
            _gateway
                ? 'It must speak Anthropic’s Messages API.'
                : 'Your key goes to $_vendor.',
            style: muted,
          ),
          if (_gateway) ...address,
          ...key,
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
          Disclosure(
            open: _more,
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: more,
            ),
          ),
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

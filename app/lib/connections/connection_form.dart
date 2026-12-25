import 'dart:convert';

import 'package:fixnum/fixnum.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.connect.client.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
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

/// A typed count of tokens: 200000, "200,000" or nothing (0); null for
/// anything else.
int? _tokens(String text) {
  final digits = text.replaceAll(RegExp(r'[\s,_]'), '');
  return digits.isEmpty ? 0 : int.tryParse(digits);
}

/// A model's id, window and longest reply, as typed.
class _Typed {
  new([TypedModel? m])
    : id = TextEditingController(text: m?.id),
      window = TextEditingController(text: _shown(m?.window)),
      reply = TextEditingController(text: _shown(m?.output));

  static String _shown(Int64? n) => n == null || n == 0 ? '' : '$n';

  final TextEditingController id;
  final TextEditingController window;
  final TextEditingController reply;

  void dispose() {
    id.dispose();
    window.dispose();
    reply.dispose();
  }
}

/// The form that adds a connection, or changes [from], whose name stays. A
/// key alone is enough for the vendor's own server, an address and a key
/// for a gateway: the rest has a value of its own.
class ConnectionForm extends StatefulWidget {
  const new({
    required this.client,
    required this.taken,
    required this.onSaving,
    required this.onSaved,
    required this.onRefused,
    super.key,
    this.from,
    this.onCancel,
  });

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
  final VoidCallback? onCancel;

  @override
  State<ConnectionForm> createState() => _ConnectionFormState();
}

class _ConnectionFormState extends State<ConnectionForm> {
  /// As last listed, which a refused save may have changed.
  Connection? get _from => widget.from;
  final _key = TextEditingController();
  late final _variable = TextEditingController(text: _from?.keyEnv);
  late final _address = TextEditingController(text: _from?.baseUrl)
    ..addListener(_typed);
  late final _name = TextEditingController(text: _from?.name);
  late final List<_Typed> _models = [
    for (final m in _from?.typed ?? const <TypedModel>[]) _Typed(m),
  ];
  late bool _fromVariable = _from?.keyEnv.isNotEmpty ?? false;
  bool _busy = false;
  String? _error;

  /// The address as last drawn: the name's hint and the warnings go by it.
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

  /// Whether the stored key and the headers were for another server.
  bool get _moved => switch (_from) {
    final c? => _origin(c.baseUrl) != _origin(_address.text),
    null => false,
  };

  bool get _keepsKey => (_from?.hasKey ?? false) && !_moved;

  /// What is wrong with the form, or null.
  String? _check() {
    if (_fromVariable && _variable.text.trim().isEmpty) {
      return 'Name the variable that has the key';
    }
    if (!_fromVariable &&
        !_keepsKey &&
        _key.text.trim().isEmpty &&
        _address.text.trim().isEmpty) {
      return 'Paste a key first';
    }
    for (final m in _models) {
      if ([m.window, m.reply].any((c) => _tokens(c.text) == null)) {
        return 'A window and a longest reply are numbers of tokens, '
            'such as 200000';
      }
    }
    return null;
  }

  void _remove(_Typed m) {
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
            keyEnv: _fromVariable ? _variable.text.trim() : '',
            typed: [
              for (final m in _models)
                if (m.id.text.trim().isNotEmpty)
                  TypedModel(
                    id: m.id.text.trim(),
                    window: Int64(_tokens(m.window.text)!),
                    output: Int64(_tokens(m.reply.text)!),
                  ),
            ],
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
    final mono = theme.code(t.text, size: 12);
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
      TextEditingController text,
      String hint, {
      bool secret = false,
      bool autofocus = false,
    }) => TextField(
      controller: text,
      obscureText: secret,
      autofocus: autofocus,
      enabled: !_busy,
      style: mono,
      decoration: InputDecoration(hintText: hint, isDense: true),
      onSubmitted: (_) => _save(),
    );

    // On one line, or where that is too narrow the id over its numbers.
    Widget model(_Typed m) => LayoutBuilder(
      key: ObjectKey(m),
      builder: (context, room) {
        final id = field(m.id, 'Model id', autofocus: m.id.text.isEmpty);
        final numbers = [
          Expanded(child: field(m.window, 'Window')),
          Expanded(child: field(m.reply, 'Longest reply')),
        ];
        final remove = IconTap(
          Icons.close,
          tooltip: 'Remove',
          size: 14,
          onTap: _busy ? null : () => _remove(m),
        );
        if (room.maxWidth >= 420) {
          return Row(
            spacing: 6,
            children: [
              Expanded(child: id),
              ...numbers,
              remove,
            ],
          );
        }
        return Column(
          spacing: 6,
          children: [
            Row(
              spacing: 6,
              children: [
                Expanded(child: id),
                remove,
              ],
            ),
            Row(spacing: 6, children: numbers),
          ],
        );
      },
    );

    return Container(
      padding: const EdgeInsets.all(13),
      decoration: cardBox(t),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Text(
            from == null ? 'Add a connection' : 'Change ${from.name}',
            style: theme.ui(t.text, weight: FontWeight.w600),
          ),
          Text(
            'For Deshi, the agent built into Nushi: a server that speaks '
            'Anthropic’s Messages API, and your key for it.',
            style: muted,
          ),
          row(
            'Key',
            Align(
              alignment: Alignment.centerLeft,
              child: Segmented(
                value: _fromVariable,
                onCard: true,
                segments: const [
                  (false, 'Pasted'),
                  (true, 'Environment variable'),
                ],
                onChanged: (v) => setState(() => _fromVariable = v),
              ),
            ),
          ),
          if (_fromVariable) ...[
            row('', field(_variable, 'ANTHROPIC_API_KEY', autofocus: true)),
            under(
              'Read from your login shell’s environment. The commands Deshi '
              'runs have it too.',
            ),
          ] else ...[
            row(
              '',
              field(
                _key,
                _keepsKey
                    ? 'Stored, paste another to replace it'
                    : 'Paste your key',
                secret: true,
                autofocus: true,
              ),
            ),
            under(tokenKept),
          ],
          if (_moved && from!.hasKey && !_fromVariable)
            under(
              'The stored key was for ${serverOf(from)}. Paste the one for '
              'this server.',
              warns: true,
            ),
          row('Address', field(_address, _vendor)),
          under(
            'Empty for Anthropic’s own server. For a gateway, the base URL '
            'it gave you.',
          ),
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
                      : () => setState(() => _models.add(_Typed())),
                ),
              ],
            ),
          ),
          for (final m in _models) row('', model(m)),
          if (_models.isNotEmpty)
            under('Window and longest reply in tokens, if you know them.'),
          if (_error case final e?)
            Padding(
              padding: const EdgeInsets.only(top: 8),
              child: Text(e, style: theme.ui(t.crashed, size: 12)),
            ),
          const SizedBox(height: 10),
          Row(
            mainAxisAlignment: MainAxisAlignment.end,
            spacing: 6,
            children: [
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

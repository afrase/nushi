import 'dart:async';

import 'package:flutter/foundation.dart' show kIsWeb;

import 'package:nushi/connections/provider_checks.dart';
import 'package:nushi/connections/provider_kind.dart';
import 'package:nushi/controls/menu.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/settings/setting_info.dart';
import 'package:nushi/settings/settings_file.dart';
import 'package:nushi/settings/settings_rows.dart';
import 'package:nushi/theme/theme.dart';

const _on = 'chats.generateTitles';
const _model = 'chats.titleModel';

/// The one agent that can make titles so far, as the setting names it.
const _deshi = 'deshi';

/// Settings › General › Chat titles (ADR 0182): whether a model titles the
/// user's new chats, and which. Off until the user turns it on, and nothing is
/// sent before they pick the model: the rows say who gets the first message,
/// as that can be another provider than the chat's. Not on the phone, which
/// has neither the settings file nor the providers.
class ChatTitlesGroup extends StatelessWidget {
  const new(this.daemon, {super.key});

  final Daemon daemon;

  @override
  Widget build(BuildContext context) => kIsWeb
      ? const SizedBox.shrink()
      : ListenableBuilder(
          listenable: Listenable.merge([daemon, daemon.settingsFile]),
          builder: (context, _) => _group(),
        );

  Widget _group() {
    if (daemon.daemonApi > 0 && !daemon.settingsFile.knows(_on)) {
      return const SizedBox.shrink(); // the version's row says it is older
    }
    final on = _value(daemon, _on) == true;
    return SettingsGroup(
      title: 'Chat titles',
      children: [
        SettingsRow(
          settingInfo(_on)!.row.split(' › ').last,
          setting: _on,
          description:
              'Sends your first message to the title model. Its provider may '
              'be different from your chat’s.',
          note:
              'Claude, Antigravity, OpenCode and Freehand title their own '
              'chats.',
          control: SettingsSwitch(
            value: on,
            run: daemon.settingsFile.value == null
                ? null
                : ({required on}) => _set(daemon, _on, on),
          ),
        ),
        if (on) _TitleModel(daemon),
      ],
    );
  }
}

/// Setting [id]'s value in force.
Object? _value(Daemon daemon, String id) => jsonOrNull(
  daemon.settingsFile.value?.values[id] ?? settingInfo(id)!.defaultJson,
);

Future<void> _set(Daemon daemon, String id, Object value) async {
  try {
    await daemon.settingsFile.edit({id: value});
  } on SettingsRefused {
    return; // said in a toast
  }
}

/// The row that picks the model, from those of Deshi's providers.
class _TitleModel extends StatefulWidget {
  const new(this.daemon);

  final Daemon daemon;

  @override
  State<_TitleModel> createState() => _TitleModelState();
}

class _TitleModelState extends State<_TitleModel> {
  /// Listed by Model providers or by an earlier visit until asked anew.
  late List<Connection>? _all = ProviderChecks.of(widget.daemon).listed;
  String? _error;

  late final _again = LoadAgain(widget.daemon, () {
    if (mounted) unawaited(_load());
  });

  @override
  void initState() {
    super.initState();
    unawaited(_load());
  }

  @override
  void dispose() {
    _again.cancel();
    super.dispose();
  }

  Future<void> _load() async {
    _again.cancel();
    try {
      final r = await widget.daemon.client.listConnections(
        ListConnectionsRequest(),
      );
      if (!mounted) return;
      setState(() {
        _all = r.connections;
        _error = null;
      });
    } on Object catch (e) {
      if (!mounted) return;
      setState(() => _error = errorText(e));
      _again.failed(e);
    }
  }

  /// [c]'s models that a chat can pick, by id: the listed ones by the server's
  /// name, then those the user added.
  static Map<String, String> _models(Connection c) => {
    for (final m in c.typed) m.id: m.id,
    for (final m in c.listed) m.id: m.name.isEmpty ? m.id : m.name,
  };

  /// Who gets what is sent to [c].
  static String _who(Connection c) {
    final place = placeOf(c);
    return place.toLowerCase() == c.name.toLowerCase()
        ? place
        : '$place (${c.name})';
  }

  @override
  Widget build(BuildContext context) {
    final t = NushiTheme.of(context).t;
    final all = _all;
    final title = settingInfo(_model)!.row.split(' › ').last;
    if (all == null) {
      return SettingsRow(
        title,
        setting: _model,
        description: _error ?? 'Loading the providers…',
        descriptionColor: _error == null ? null : t.crashed,
        descriptionBusy: _error == null,
        control: _error == null
            ? null
            : Button(label: 'Try again', onPressed: _load),
      );
    }
    final picked = switch (_value(widget.daemon, _model)) {
      final String s => s,
      _ => '',
    };
    final [agent, name, id] = switch (picked.split('/')) {
      [final a, final c, ...final m] => [a, c, m.join('/')],
      _ => [picked, '', ''],
    };
    final of = agent == _deshi && id.isNotEmpty
        ? all.where((c) => c.name == name).firstOrNull
        : null;
    final any = all.any((c) => _models(c).isNotEmpty);
    final (words, wrong) = switch (of) {
      final c? => ('Deshi sends first messages to ${_who(c)}.', false),
      _ when !any => (
        all.isEmpty
            ? 'Add a model provider for Deshi first. No titles are generated '
                  'yet.'
            : 'Deshi’s providers list no models, so no titles are generated.',
        true,
      ),
      _ when picked.isEmpty => (
        'Choose one of Deshi’s models. No titles are generated until you do.',
        true,
      ),
      _ when agent != _deshi || id.isEmpty => (
        '“$picked” isn’t one of Deshi’s models, so no titles are generated.',
        true,
      ),
      _ => (
        'Deshi’s provider “$name” is gone, so no titles are generated. '
            'Choose another model.',
        true,
      ),
    };
    return SettingsRow(
      title,
      setting: _model,
      stackBelow: 460,
      description: words,
      descriptionColor: wrong ? t.needs : null,
      control: !any
          ? Button(
              label: 'Model providers',
              onPressed: () =>
                  widget.daemon.openSettings(section: .connections),
            )
          : MenuField(
              label: ConstrainedBox(
                constraints: const BoxConstraints(maxWidth: 240),
                child: Text.rich(
                  of == null
                      ? TextSpan(
                          text: picked.isEmpty ? 'Choose a model' : picked,
                        )
                      : TextSpan(
                          children: [
                            TextSpan(
                              text: 'Deshi ',
                              style: TextStyle(color: t.textMuted),
                            ),
                            TextSpan(text: _models(of)[id] ?? id),
                          ],
                        ),
                  overflow: TextOverflow.ellipsis,
                ),
              ),
              entries: [
                for (final c in all)
                  for (final MapEntry(:key, :value) in _models(c).entries)
                    MenuEntry(
                      value,
                      detail: _who(c),
                      checked: c.name == of?.name && key == id,
                      onPick: () =>
                          _set(widget.daemon, _model, '$_deshi/${c.name}/$key'),
                    ),
              ],
            ),
    );
  }
}

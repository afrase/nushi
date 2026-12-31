import 'package:flutter/foundation.dart' show kIsWeb;
import 'package:flutter/services.dart' show LogicalKeyboardKey;

import 'package:nushi/alerts/alerts_settings.dart';
import 'package:nushi/controls/controls.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/daemon/login_item.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/keys/keys.dart';
import 'package:nushi/keys/vim_bindings.dart' show vimStopKey;
import 'package:nushi/keys/vim_key_names.dart' show vimEnterText;
import 'package:nushi/settings/daemon_choice.dart';
import 'package:nushi/settings/daemon_settings.dart';
import 'package:nushi/settings/settings.dart';
import 'package:nushi/settings/settings_broken_notice.dart';
import 'package:nushi/settings/settings_chat_titles.dart';
import 'package:nushi/settings/settings_rows.dart';
import 'package:nushi/settings/settings_updates.dart';
import 'package:nushi/spelling/speller.dart';
import 'package:nushi/text/plain_text.dart';
import 'package:nushi/transcript/copy_selection.dart' show CopyForm;
import 'package:nushi/web/web_views.dart';

/// The choices for when idle chats sleep, in minutes; 0: never.
const _sleepAfter = {
  0: 'Never',
  15: '15 minutes',
  30: '30 minutes',
  60: '1 hour',
  120: '2 hours',
  300: '5 hours',
};

String _sleepLabel(int m) => _sleepAfter[m] ?? counted(m, 'minute');

/// Settings › General: the chats' group (when idle chats sleep, whether
/// the composer checks spelling, whether Enter starts a line or sends,
/// where a chat's local links open), whether a model titles new chats, the
/// notifications, then whether the daemon starts at login with the
/// updates. Its daemon rows show once [settings] came.
class GeneralSection extends StatelessWidget {
  const new({required this.daemon, required this.settings, super.key});

  final Daemon daemon;
  final DaemonSettings settings;

  @override
  Widget build(BuildContext context) => SettingsPage(
    title: 'General',
    children: [
      SettingsBrokenNotice(daemon),
      _ChatsGroup(settings),
      ChatTitlesGroup(daemon),
      const NotificationsGroup(),
      // Start at login starts the usual data folder's daemon, not chats:
      // it heads the updates' group, which it joins once the system says
      // whether it's on.
      if (startAtLoginOffered)
        StartAtLogin(group: _startup)
      else
        _startup(const []),
    ],
  );

  /// The group of how Nushi starts and updates: [login] (Start at login's
  /// rows) then the updates' once the daemon said; either alone if the
  /// other has none.
  Widget _startup(List<Widget> login) => ValueListenableBuilder(
    valueListenable: settings,
    builder: (context, set, _) => switch (set) {
      final s? when s.hasCheckUpdates() => UpdatesGroup(
        daemon: daemon,
        settings: settings,
        login: login,
      ),
      _ when login.isNotEmpty => SettingsGroup(
        title: 'Startup',
        children: login,
      ),
      _ => const SizedBox.shrink(),
    },
  );
}

/// Settings › General's first group, one card of the chat's settings that
/// were each a group of one row: when idle chats sleep and whether agents
/// can message chats (the daemon's, once it said; ADR 0170), spelling
/// (the app's own preference, where there's a checker; ADR 0083), whether
/// Enter starts a line in the boxes that send (ADR 0147), the
/// transcript's Vim keys (ADR 0157; on the desktop), local links in a
/// browser tab beside the chat (ADR 0094; where there are web views).
class _ChatsGroup extends StatelessWidget {
  const new(this.settings);

  final DaemonSettings settings;

  @override
  Widget build(BuildContext context) => ValueListenableBuilder(
    valueListenable: settings,
    builder: (context, set, _) => _group(context, set),
  );

  Widget _group(BuildContext context, Settings? set) {
    final rows = [
      if (set?.sleepAfterMinutes case final sleep?)
        SettingsRow(
          'Sleep idle chats',
          setting: 'chats.sleepAfterMinutes',
          stackBelow: 360,
          description: 'The agent stops; your next message wakes it.',
          control: DaemonChoiceField(
            settings: settings,
            choices: _sleepAfter,
            now: sleep,
            words: _sleepLabel(sleep),
            label: sleep == 0 ? 'Never' : 'After ${_sleepLabel(sleep)}',
            set: (s, minutes) => s.sleepAfterMinutes = minutes,
          ),
        ),
      if (set != null)
        SettingsRow(
          'Agents can message chats',
          setting: 'chats.agentsMessageChats',
          description:
              'They can send your other chats messages and start chats.',
          note: 'Turning this off discards queued messages from other chats.',
          control: SettingsSwitch(
            value: set.agentsMessageChats,
            run: ({required on}) =>
                settings.change((s) => s.agentsMessageChats = on),
          ),
        ),
      if (speller != null)
        PrefSwitchRow(
          'Check spelling while typing',
          checkSpelling,
          setting: 'chats.checkSpelling',
          description: 'Typos get a dotted underline.',
        ),
      PrefSwitchRow(
        'Enter starts a new line',
        enterStartsLine,
        setting: 'chats.enterStartsNewLine',
        description: 'Send with $cmdEnterLabel or the Send button.',
      ),
      const _CopyRow(),
      // The desktop's only (ADR 0157): the phone's transcript has no keys.
      // Its words name the enter and stop keys as bound.
      if (!kIsWeb)
        ListenableBuilder(
          listenable: Listenable.merge([vimKeys, vimBindings]),
          builder: (context, _) => SettingsRow(
            'Vim mode',
            setting: 'vim.enable',
            description:
                'Move a cursor through the transcript and select text '
                "with Vim's keys.",
            // Its own line: a description is one.
            note:
                '$vimEnterText in the message box starts it; '
                '${keyLabel(vimStopKey)} stops the turn.',
            control: SettingsSwitch(
              value: vimKeys.value,
              onChanged: (v) => vimKeys.value = v,
            ),
          ),
        ),
      if (webEmbedded)
        PrefSwitchRow(
          'Open local links in built-in browser',
          linksInBrowserTab,
          setting: 'chats.openLocalLinksInBrowser',
          description: 'Dev servers open in a tab beside the chat.',
        ),
    ];
    if (rows.isEmpty) return const SizedBox.shrink();
    return SettingsGroup(title: 'Chats', children: rows);
  }
}

/// The form ⌘C, Vim's `y` and the menu's Copy copy a selection in
/// ([copySelectionAs]): Markdown or as shown; ⇧⌘C gives the other.
class _CopyRow extends StatelessWidget {
  const new();

  @override
  Widget build(BuildContext context) => ValueListenableBuilder(
    valueListenable: copySelectionAs,
    builder: (context, form, _) => SettingsRow(
      'Copy selected text as',
      setting: 'chats.copySelectionAs',
      stackBelow: 420,
      description:
          "For ${cmdLabel(LogicalKeyboardKey.keyC)}, Vim's y and Copy. "
          '${keyLabel(const Cmd(LogicalKeyboardKey.keyC, shift: true))} '
          'copies the other.',
      control: Segmented<CopyForm>(
        key: const ValueKey('copy-selection-as'),
        value: form,
        onCard: true,
        segments: const [
          (CopyForm.markdown, 'Markdown'),
          (CopyForm.shown, 'As shown'),
        ],
        onChanged: (f) => copySelectionAs.value = f,
      ),
    ),
  );
}

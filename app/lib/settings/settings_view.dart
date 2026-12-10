import 'dart:io';

import 'package:flutter/scheduler.dart';
import 'package:flutter/services.dart';
import 'package:nushi/agents/agents_page.dart';
import 'package:nushi/agents/mcp/mcp.dart';
import 'package:nushi/agents/skills/skills.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/github/github_settings.dart';
import 'package:nushi/github/send_to_agent.dart';
import 'package:nushi/jira/jira_settings.dart';
import 'package:nushi/keys/keys.dart';
import 'package:nushi/settings/daemon_settings.dart';
import 'package:nushi/settings/history_section.dart';
import 'package:nushi/settings/logs_section.dart';
import 'package:nushi/settings/remote.dart';
import 'package:nushi/settings/settings_appearance.dart';
import 'package:nushi/settings/settings_broken_notice.dart';
import 'package:nushi/settings/settings_corner.dart';
import 'package:nushi/settings/settings_general.dart';
import 'package:nushi/settings/settings_json_toggle.dart';
import 'package:nushi/settings/settings_json_view.dart';
import 'package:nushi/settings/settings_nav.dart';
import 'package:nushi/settings/settings_rows.dart';
import 'package:nushi/settings/settings_terminal.dart';
import 'package:nushi/settings/shortcuts/settings_shortcuts.dart';
import 'package:nushi/theme/theme.dart';
import 'package:nushi/usage/usage_page.dart';

const settingsKey = Cmd(LogicalKeyboardKey.comma, id: 'settings');

/// Settings, open over the window (ADR 0087; ⌘,, Esc or Close shut it): a
/// nav of sections and the picked one's page. The daemon's settings are
/// asked for each time it opens ([DaemonSettings]), for the pages that
/// show them.
class SettingsView extends StatefulWidget {
  const new(this.daemon, {super.key});

  final Daemon daemon;

  @override
  State<SettingsView> createState() => _SettingsViewState();
}

class _SettingsViewState extends State<SettingsView> {
  late final DaemonSettings _settings;

  /// The integrations with an account that works, for the nav's dots: as
  /// known when Settings opens, then as their pages say.
  final Set<SettingsSection> _connected = {};

  Daemon get daemon => widget.daemon;

  /// Marks [s] connected or not, as its page or a listing found it.
  void _connect(SettingsSection s, {required bool on}) {
    if (!mounted || _connected.contains(s) == on) return;
    setState(() => on ? _connected.add(s) : _connected.remove(s));
  }

  /// The integrations already known to work this launch, without asking
  /// anything: a GitHub listing that found a host signed in, a Jira check
  /// that said who. Each page then marks its own as it finds it.
  void _knownConnected() {
    if (githubSignedInKnown(daemon)) _connected.add(.github);
    if (jiraConnectedKnown) _connected.add(.jira);
  }

  /// What Edit as JSON shows, as last built: whether it's there, whether
  /// it works, Unsaved before it, and the daemon restarting.
  (bool, bool, bool, bool) _corner = (false, false, false, false);

  (bool, bool, bool, bool) get _cornerNow => (
    SettingsJsonToggle.shows(daemon),
    SettingsJsonToggle.works(daemon),
    daemon.settingsFile.json.unsaved,
    daemon.restarting,
  );

  @override
  void initState() {
    super.initState();
    _settings = DaemonSettings(daemon);
    _knownConnected();
    _corner = _cornerNow;
    if (!daemon.remote) {
      daemon.addListener(_heard);
      daemon.settingsFile.addListener(_heard);
      daemon.settingsFile.json.addListener(_heard);
    }
  }

  @override
  void dispose() {
    if (!daemon.remote) {
      daemon.removeListener(_heard);
      daemon.settingsFile.removeListener(_heard);
      daemon.settingsFile.json.removeListener(_heard);
    }
    _settings.dispose();
    super.dispose();
  }

  /// Builds Settings again when Edit as JSON comes, goes or starts to
  /// work, Unsaved before it, or the daemon's restart: after the frame
  /// when heard while one is built (the file's view reads the file as
  /// it's made).
  void _heard() {
    if (!mounted || _cornerNow == _corner) return;
    final phase = SchedulerBinding.instance.schedulerPhase;
    if (phase == SchedulerPhase.persistentCallbacks) {
      WidgetsBinding.instance.addPostFrameCallback((_) => _heard());
      return;
    }
    setState(() => _corner = _cornerNow);
  }

  /// The folder MCP servers and Skills show when none was picked.
  String get _folder =>
      daemon.selected?.folder ?? Platform.environment['HOME'] ?? '/';

  Widget _page(SettingsSection s) => switch (s) {
    SettingsSection.general => GeneralSection(
      daemon: daemon,
      settings: _settings,
    ),
    SettingsSection.appearance => AppearanceSection(daemon: daemon),
    SettingsSection.terminal => TerminalSection(daemon: daemon),
    SettingsSection.shortcuts => const ShortcutsSection(),
    SettingsSection.history => HistorySection(
      daemon: daemon,
      settings: _settings,
    ),
    SettingsSection.usage => UsageSection(daemon: daemon),
    SettingsSection.remote => SettingsPage(
      title: s.title,
      children: [RemoteSection(daemon.client, daemon: daemon)],
    ),
    SettingsSection.agents => SettingsPage(
      title: s.title,
      children: [AgentsPage(daemon.client, marked: daemon.settingsOpen?.agent)],
    ),
    SettingsSection.mcp => McpView(
      daemon: daemon,
      folder: daemon.mcpFolder ?? _folder,
    ),
    SettingsSection.skills => SkillsView(
      daemon: daemon,
      folder: daemon.skillsFolder ?? _folder,
    ),
    SettingsSection.jira => SettingsPage(
      title: s.title,
      children: [
        JiraPage(daemon, onSites: (s) => _connect(.jira, on: jiraConnected(s))),
      ],
    ),
    SettingsSection.github => SettingsPage(
      title: s.title,
      children: [
        SettingsBrokenNotice(daemon),
        GitHubPage(
          daemon,
          onHosts: (h) => _connect(.github, on: githubConnected(h)),
        ),
      ],
    ),
    SettingsSection.logs => LogsSection(daemon: daemon, settings: _settings),
  };

  /// Whether the settings file shows in place of the rows (Edit as
  /// JSON): only with a daemon that has its text.
  bool get _json =>
      (daemon.settingsOpen?.json ?? false) &&
      !daemon.remote &&
      daemon.settingsFile.hasText;

  @override
  Widget build(BuildContext context) {
    final section = daemon.settingsOpen?.section ?? daemon.lastSettings;
    final json = _json;
    _corner = _cornerNow;
    final corner = _corner.$1
        ? SettingsJsonToggle.about(unsaved: !json && _corner.$3)
        : 0.0;
    return Row(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        SettingsNav(
          // The file's view is no page: none is picked while it shows.
          section: json ? null : section,
          connected: _connected,
          onPick: (s) =>
              daemon.leaveSettings(() => daemon.openSettings(section: s)),
        ),
        Expanded(
          child: Stack(
            children: [
              Positioned.fill(
                child: SettingsCorner(
                  room: SettingsJsonToggle(daemon, json: json, ghost: true),
                  about: corner,
                  child: json
                      ? SettingsJsonView(
                          key: const ValueKey('settings-json'),
                          daemon: daemon,
                        )
                      : KeyedSubtree(
                          key: ValueKey(section),
                          child: _page(section),
                        ),
                ),
              ),
              // One title: Close sits at the end of the page's title line,
              // not on a bar of its own over it; Edit as JSON before it, the
              // same on every page.
              Positioned(
                top: SettingsPage.titleTop,
                right: SettingsPage.closeInset,
                height: SettingsPage.titleHeight,
                // On the page's own fill: a page scrolled under them shows
                // its rows cut at their edge, not through a faded button.
                child: DecoratedBox(
                  decoration: BoxDecoration(
                    color: NushiTheme.of(context).t.base,
                    borderRadius: BorderRadius.circular(NushiTheme.control),
                  ),
                  child: Row(
                    mainAxisSize: MainAxisSize.min,
                    children: [
                      SettingsJsonToggle(daemon, json: json),
                      IconTap(
                        Icons.close,
                        tooltip: withKey('Close', 'Esc'),
                        onTap: daemon.closeSettings,
                      ),
                    ],
                  ),
                ),
              ),
            ],
          ),
        ),
      ],
    );
  }
}

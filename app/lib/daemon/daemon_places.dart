part of 'daemon.dart';

/// What shows in the chat's place, and moving between those.
extension DaemonPlaces on Daemon {
  /// Whether the selected chat shows in the window: nothing (the trust
  /// card, Jira, GitHub) is in its place and Settings isn't open over it;
  /// in the assistant's place, its chat (ADR 0168), on any of its pages.
  /// What a chat's tabs, files and actions need.
  bool get chatShows =>
      selected != null &&
      trustAsk == null &&
      settingsOpen == null &&
      switch (place) {
        ChatPlace() => !_assistantPicked,
        AssistantPlace() => _assistantPicked,
        _ => false,
      };

  /// Whether the selected chat's transcript is in sight: [chatShows], but
  /// in the assistant's place only on Today, as its other pages take the
  /// transcript's place (ADR 0168). What the daemon is told the Mac views
  /// (so a turn ending on Schedules is unseen, notified and pushed), what
  /// holds a notification back, and when a character typed goes on to the
  /// chat's box (`type_to_box.dart`).
  bool get transcriptShows =>
      chatShows &&
      switch (place) {
        AssistantPlace(:final page) => page == AssistantPage.today,
        _ => true,
      };

  /// Whether the assistant's chat is the one picked.
  bool get _assistantPicked =>
      selectedId != null && selectedId == assistantChat?.id;

  /// Shows [to] in the chat's place (picking a chat goes there too);
  /// Settings shuts, as for anything that takes the user elsewhere. A
  /// trust card asking is left: that's a no. The assistant's place picks
  /// its chat, and leaving it picks again the chat picked before.
  void go(Place to) {
    _leaveTrust();
    settingsOpen = null;
    final from = place;
    place = switch (to) {
      AssistantPlace(:final page) when shownPage(page) != page =>
        AssistantPlace(shownPage(page)),
      _ => to,
    };
    if (to is AssistantPlace) {
      _pickAssistant();
    } else if (from is AssistantPlace) {
      _leaveAssistant(show: to is ChatPlace);
    }
    _changed();
  }

  /// Picks the assistant's chat, keeping the chat picked before it.
  void _pickAssistant() {
    final chat = assistantChat;
    if (chat == null || selectedId == chat.id) return;
    chatBehindAssistant = selectedId;
    _pick(chat.id);
  }

  /// Picks again the chat picked before the assistant's place opened, if
  /// it's still there, [show]n when it's what the window shows next.
  void _leaveAssistant({required bool show}) {
    final behind = chatBehindAssistant;
    chatBehindAssistant = null;
    if (!_assistantPicked && selectedId != null) return;
    selectedId = chats.containsKey(behind) ? behind : null;
    if (selected case final chat? when show) {
      unawaited(_load(chat));
      shown();
    }
  }

  /// Whether Back and Forward have somewhere to go (ADR 0119).
  bool get canGoBack => visits.can(-1, isLive);
  bool get canGoForward => visits.can(1, isLive);

  /// Back and Forward: the place visited before, or after going back,
  /// opened as a pick does; a chat deleted or archived since is passed
  /// over.
  void goBack() => _revisit(-1);
  void goForward() => _revisit(1);

  void _revisit(int step) {
    switch (visits.step(step, isLive)) {
      case Visit(:final chat?):
        select(chat);
      case Visit(:final place):
        go(place);
      case null:
    }
  }

  /// Whether [v] can still be gone to: its chat is there, unarchived;
  /// the assistant's place while it has its chat (it's on).
  bool isLive(Visit v) => switch (v) {
    Visit(place: AssistantPlace()) => assistantChat != null,
    Visit(chat: null) => true,
    Visit(:final chat?) => chats[chat]?.archived == false,
  };

  /// Leaves Jira or GitHub for the chat.
  void back() {
    if (place is ChatPlace) return;
    go(const ChatPlace());
  }

  /// Opens [to] in the chat's place, or leaves it when it shows (the
  /// sidebar's rows, the palette's Jira and GitHub).
  void toggle(Place to) =>
      place.runtimeType == to.runtimeType ? back() : go(to);

  /// Opens Settings over the window at [section] (the one showing, else
  /// the last one shown, when null), or moves it there; a [folder] for MCP
  /// servers or Skills, an [agent] for Skills (whose skills), MCP servers
  /// (whose part is unfolded) or Agents (the row marked). A trust card
  /// asking is left: that's a no.
  ///
  /// With [json] the settings file shows in place of the rows (ADR 0166),
  /// at the setting [key] when given; a move elsewhere from here never
  /// asks about the file's unsaved edits, which the file's view keeps
  /// (`SettingsJson`): the user's own moves go through [leaveSettings].
  /// Left null, with no [section] asked for, it shows while it keeps
  /// unsaved edits (⌘, again after a move the user didn't make), as VS
  /// Code reopens a changed editor.
  void openSettings({
    SettingsSection? section,
    String? folder,
    String? agent,
    bool? json,
    String? key,
  }) {
    json ??= section == null && !remote && settingsFile.json.unsaved;
    final s = section ?? settingsOpen?.section ?? lastSettings;
    if (folder != null && s == SettingsSection.mcp) mcpFolder = folder;
    if (folder != null && s == SettingsSection.skills) skillsFolder = folder;
    if (agent != null && s == SettingsSection.skills) skillsAgent = agent;
    if (agent != null && s == SettingsSection.mcp) {
      mcpFolded.value = {...mcpFolded.value}..remove(agent);
    }
    _leaveTrust();
    lastSettings = s;
    settingsOpen = SettingsAt(
      s,
      agent: s == SettingsSection.agents ? agent : null,
      json: json,
      key: json ? key : null,
    );
    _changed();
  }

  /// Shuts Settings, leaving the window as it was: by the user's hand
  /// (Esc, Close, ⌘,, a menu bar item), so the settings file's unsaved
  /// edits are asked about first ([leaveSettings]); [then], what the
  /// user asked for once it's shut, runs only if it was (not on Cancel).
  void closeSettings([VoidCallback? then]) => leaveSettings(() {
    if (settingsOpen != null) {
      settingsOpen = null;
      _changed();
    }
    then?.call();
  });

  /// Does [then], a move of the user's away from the settings file's view
  /// (Settings shut, another section, the Settings segment), once
  /// [settingsLeave] says it may: it asks about unsaved edits (Save,
  /// Discard, Cancel). At once when nothing asks.
  void leaveSettings(VoidCallback then) {
    final ask = settingsLeave;
    if (ask == null || settingsOpen?.json != true) {
      then();
      return;
    }
    unawaited(
      ask().then((go) {
        if (go) then();
      }),
    );
  }

  /// ⌘, and the menu's Settings…: opens Settings, or shuts it.
  void toggleSettings() =>
      settingsOpen == null ? openSettings() : closeSettings();

  /// Settings › MCP servers on [folder]; with [agent], that agent's part
  /// unfolded, so the page opens on it (the assistant's menu, on its
  /// agent).
  void showMcp(String folder, {String? agent}) =>
      openSettings(section: SettingsSection.mcp, folder: folder, agent: agent);

  void showSkills(String folder, {String? agent}) => openSettings(
    section: SettingsSection.skills,
    folder: folder,
    agent: agent,
  );

  void dismissNotice() {
    notice = null;
    _changed();
  }

  /// The user went elsewhere while a trust card asked: that's a no, and
  /// a bar says so, or the chat asked for would just not appear.
  void _leaveTrust() {
    final ask = trustAsk;
    if (ask == null || ask.answer.isCompleted) return;
    ask.decide(start: false);
    notice = ask.left;
  }
}

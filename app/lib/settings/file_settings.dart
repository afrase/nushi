import 'package:nushi/gen/nushi/v1/nushi.pb.dart' show Settings;
import 'package:nushi/settings/settings.dart';
import 'package:nushi/sidebar/arrangement.dart'
    show ProjectSort, RowPart, SortBy;

// The settings of `User/settings.json` (ADR 0166), by their ids in the
// file: the one list of them is `internal/usersettings/list.json`, which
// the tests check these against, both ways. A setting the app applies is
// a `Pref` here, which keeps its copy in `app.json`; one the daemon
// applies is a field of its `Settings`. Every preference is one, whether
// a row in Settings, a menu or a pane's option changes it (the
// amendment of 2026-12-16). Kept state (pane widths, tabs, chat ids,
// folds, seen marks, last picks), secrets, accounts and grants (Allowed
// sites) are no settings of the file.

/// A setting of the file the app applies: its [id] there and the [pref]
/// holding it, read from the file's JSON value and written as one.
final class FileSetting<T> {
  const new(
    this.id,
    this.pref, {
    this._toFile,
    this._fromFile,
    this.slow = false,
  });

  /// Its key in the file.
  final String id;

  /// Where the app holds it, and keeps its copy (`app.json`).
  final Pref<T> pref;

  /// Whether a change is written a second after the last rather than
  /// 200 ms: text typed in a field, as VS Code's Settings editor waits
  /// longer for a text box.
  final bool slow;

  // Its value as the file has it, when not as `app.json` keeps it; and
  // read from the file's, when not as `app.json`'s is (never an error;
  // null, the key not there, reads as the default). Private, and called
  // only in its methods: a list of them holds each as a
  // FileSetting<Object?>.
  final Object? Function(T value)? _toFile;
  final T Function(Object? json)? _fromFile;

  /// The pref's value as the file has it.
  Object? get value => json(pref.value);

  /// [v] as the file has it: as `app.json` keeps it unless it says
  /// otherwise.
  Object? json(T v) => switch (_toFile) {
    final to? => to(v),
    null => pref.savingOf(v),
  };

  /// The file's value of the default.
  Object? get defaultValue => json(read(null));

  /// The file's [value] (null for none) as the pref's.
  T read(Object? value) => switch (_fromFile) {
    final from? => from(value),
    null => pref.fromSaved(value),
  };

  /// Gives the pref the file's [value] (null for none: the default).
  void take(Object? value) => pref.value = read(value);
}

/// The settings of the file the app applies, in the list's order.
final List<FileSetting<Object?>> appFileSettings = [
  FileSetting('appearance.mode', appearance),
  FileSetting('appearance.theme', colorTheme),
  FileSetting('appearance.chatFullWidth', chatFullWidth),
  FileSetting('appearance.projectRail', projectRail),
  FileSetting('appearance.pinnedFromEveryProject', pinnedEveryProject),
  FileSetting('files.showWhitespace', showWhitespace),
  FileSetting<bool?>(
    'files.newCodeEditor',
    newCodeEditor,
    toFile: (on) => on ?? newEditorDefault,
  ),
  FileSetting<int>(
    'files.tabSize',
    tabSize,
    // 8.0 is 8 in the file, as the daemon reads it.
    fromFile: (v) => v is num && tabSizes.contains(v) ? v.toInt() : 4,
  ),
  FileSetting('files.indentGuides', indentGuides),
  FileSetting('files.scrollPastEnd', scrollPastEnd),
  FileSetting('files.previewTabs', previewTabs),
  FileSetting('files.treePosition', filesTreeSide),
  FileSetting('changes.unifiedDiffs', diffUnified),
  FileSetting('changes.flatList', changesFlat),
  FileSetting('files.showTree', filesTree),
  FileSetting('files.showIgnored', filesIgnored),
  FileSetting('files.wordWrap', wrapLines),
  FileSetting('files.blame', filesBlame),
  FileSetting('sidebar.groupBy', sidebarGroupBy),
  FileSetting('sidebar.sortBy', sidebarSort),
  FileSetting('sidebar.sortAscending', sidebarAscending),
  FileSetting<Map<String, ProjectSort>>(
    'sidebar.projectSorts',
    projectSorts,
    // A sort, then "ascending" for the other way: the object `app.json`
    // keeps would need a type of its own in the file.
    toFile: (sorts) => {
      for (final MapEntry(:key, :value) in sorts.entries)
        key: [value.sort.name, if (value.ascending) 'ascending'],
    },
    fromFile: (v) => {
      if (v is Map)
        for (final MapEntry(:key, :value) in v.entries)
          if ((key, _projectSort(value)) case (final String k, final s?)) k: s,
    },
  ),
  FileSetting<Set<RowPart>>(
    'sidebar.rowShows',
    sidebarShows,
    // In the menu's order, whatever order they were picked in, so a
    // value is its default however it came to be.
    toFile: (parts) => [
      for (final p in RowPart.values)
        if (parts.contains(p)) p.name,
    ],
  ),
  FileSetting('fonts.app', appFont),
  FileSetting('fonts.code', codeFont),
  FileSetting('terminal.font', terminalFont),
  FileSetting('terminal.fontSize', terminalFontSize),
  FileSetting('chats.checkSpelling', checkSpelling),
  FileSetting('chats.enterStartsNewLine', enterStartsLine),
  FileSetting('chats.copySelectionAs', copySelectionAs),
  FileSetting('vim.enable', vimKeys),
  FileSetting<Map<String, String>>(
    'keyboard.shortcuts',
    shortcutKeys,
    // The choices alone, both ways: `app.json`'s copy also keeps a newer
    // app's entries of a shape this one doesn't read, which the file,
    // strings only, would refuse, and which its read would forget.
    toFile: (keys) => keys,
    fromFile: (v) => {
      if (v is Map)
        for (final MapEntry(:key, :value) in v.entries)
          if ((key, value) case (final String k, final String text)) k: text,
    },
  ),
  FileSetting('vim.bindings', vimBindings),
  FileSetting('chats.openLocalLinksInBrowser', linksInBrowserTab),
  FileSetting('notifications.chatNeedsYou', alertNeedsYou),
  FileSetting('notifications.turnEnds', alertFinished),
  FileSetting('notifications.turnFails', alertFailed),
  FileSetting('notifications.sound', alertSound),
  FileSetting('notifications.badge', dockBadge),
  FileSetting('startup.startAtLogin', startAtLogin),
  FileSetting('github.reviewBots.showFindings', githubFindings),
  FileSetting<String>(
    'github.reviewBots.logins',
    githubFindingBots,
    toFile: commaList,
    fromFile: (v) => _commaText(v, 'github-actions'),
    slow: true,
  ),
  FileSetting<String>(
    'github.reviewBots.headings',
    githubFindingHeadings,
    toFile: commaList,
    fromFile: (v) => _commaText(v, findingHeadingsDefault),
    slow: true,
  ),
  FileSetting('github.replyCardAsks', cardAsks, slow: true),
  FileSetting('github.inbox.teamReviews', githubTeamReviews),
  FileSetting('github.inbox.myFoldersOnly', githubKnownRepos),
  FileSetting<int>(
    'github.inbox.updatedWithinDays',
    githubDays,
    // 30.0 is 30 in the file, as the daemon reads it.
    fromFile: (v) => switch (v) {
      final int n when n >= 0 => n,
      final double n when n.isFinite && n >= 0 && n % 1 == 0 => n.toInt(),
      _ => 90,
    },
  ),
  FileSetting<Map<String, List<String>>>(
    'github.inbox.hidden',
    githubHidden,
    toFile: _withoutEmpty,
  ),
  FileSetting<Map<String, List<String>>>(
    'github.inbox.owners',
    githubOwners,
    toFile: _withoutEmpty,
  ),
  FileSetting<Map<String, List<String>>>('jira.lists.assignee', jiraAssignee),
  FileSetting('usage.range', usageRange),
];

/// A project's sort as the file has it, a sort's name first and
/// "ascending" after it for the other way; null for any other list, which
/// leaves the project on the sidebar's sort.
ProjectSort? _projectSort(Object? v) => switch (v) {
  [final String name] || [final String name, 'ascending'] => switch (SortBy
      .values
      .asNameMap()[name]) {
    final sort? => ProjectSort(sort, ascending: v.length == 2),
    null => null,
  },
  _ => null,
};

/// [byHost] without the hosts whose lists are empty: nothing hidden on
/// one is no line in the file.
Map<String, List<String>> _withoutEmpty(Map<String, List<String>> byHost) => {
  for (final MapEntry(:key, :value) in byHost.entries)
    if (value.isNotEmpty) key: value,
};

/// The settings of the file the app applies that came after the first move
/// of `app.json`'s prefs into it (ADR 0166's amendments of 2026-12-15 and
/// 2026-12-16): an app that made that move before they came moves each
/// once more, as it moved the rest ([settingsMovedLater]), so a value
/// kept only in `app.json` isn't lost to the default.
const Set<String> settingsAddedLater = {
  ...settingsAddedDec15,
  ...settingsAddedDec16,
};

/// The settings of the file the app applies added on 2026-12-15.
const Set<String> settingsAddedDec15 = {
  'files.tabSize',
  'files.indentGuides',
  'files.scrollPastEnd',
  'files.previewTabs',
  'files.treePosition',
  'changes.unifiedDiffs',
  'changes.flatList',
};

/// The settings of the file the app applies added on 2026-12-16, when
/// every preference joined it: the menus' and panes' options, Start at
/// login, and the keys.
const Set<String> settingsAddedDec16 = {
  'keyboard.shortcuts',
  'vim.bindings',
  'files.showTree',
  'files.showIgnored',
  'files.wordWrap',
  'files.blame',
  'sidebar.groupBy',
  'sidebar.sortBy',
  'sidebar.sortAscending',
  'sidebar.rowShows',
  'sidebar.projectSorts',
  'github.inbox.teamReviews',
  'github.inbox.myFoldersOnly',
  'github.inbox.updatedWithinDays',
  'github.inbox.hidden',
  'github.inbox.owners',
  'jira.lists.assignee',
  'usage.range',
  'startup.startAtLogin',
};

/// The settings of the file a daemon knows only from `deshiPromptApi` on.
const Set<String> settingsOfDeshiPromptApi = {'deshi.instructions'};

/// The settings of the file a daemon knows only from `deshiApisApi` on.
const Set<String> settingsOfDeshiApisApi = {'deshi.prompt', 'deshi.modelsDev'};

/// The settings the daemon knows only from `deshiPruningApi` on.
const Set<String> settingsOfDeshiPruningApi = {'deshi.pruneContext'};

/// The settings the daemon knows only from `deshiProjectInstructionsApi` on.
const Set<String> settingsOfDeshiProjectInstructionsApi = {
  'deshi.projectInstructions',
};

/// The settings the daemon knows only from `chatTitlesApi` on.
const Set<String> settingsOfChatTitlesApi = {
  'chats.generateTitles',
  'chats.titleModel',
};

/// The settings the daemon knows only from `deshiLivePlansApi` on.
const Set<String> settingsOfDeshiLivePlansApi = {'deshi.livePlans'};

/// [text]'s comma-separated words as a list, blanks around each and empty
/// ones left out: a list setting kept in `app.json` as one line.
List<String> commaList(String text) => [
  for (final w in text.split(','))
    if (w.trim().isNotEmpty) w.trim(),
];

/// A list of words from the file as `app.json` keeps it, one line with
/// commas; [or] for anything else.
String _commaText(Object? v, String or) =>
    v is List && v.every((w) => w is String) ? v.join(', ') : or;

/// A setting of the file the daemon applies, which the app shows in a
/// row from the daemon's `Settings`: its field there, read as the file's
/// value; or, null, a setting whose row changes it through its own call
/// (Remote access's SetRemote, the assistant's SetAssistant,
/// SetAssistantAgent and SetAssistantOffers), which the daemon writes into
/// the file, or one that only the file has (`deshi.instructions`).
typedef DaemonFileSetting = ({String id, Object? Function(Settings s)? value});

/// The settings of the file the daemon applies, in the list's order.
final List<DaemonFileSetting> daemonFileSettings = [
  (id: 'chats.sleepAfterMinutes', value: (s) => s.sleepAfterMinutes),
  (id: 'chats.agentsMessageChats', value: (s) => s.agentsMessageChats),
  (id: 'chats.generateTitles', value: null),
  (id: 'chats.titleModel', value: null),
  (id: 'updates.checkForUpdates', value: (s) => s.checkUpdates),
  (id: 'history.keepTranscripts', value: (s) => s.keepTranscripts),
  (id: 'history.deleteCopiesAfterDays', value: (s) => s.transcriptDays),
  (id: 'logs.debugLines', value: (s) => s.debugLog),
  (id: 'remote.enable', value: null),
  (id: 'remote.relay', value: null),
  (id: 'assistant.enable', value: null),
  (id: 'assistant.agent', value: null),
  (id: 'assistant.offers', value: null),
  (id: 'deshi.prompt', value: null),
  (id: 'deshi.instructions', value: null),
  (id: 'deshi.modelsDev', value: null),
  (id: 'deshi.pruneContext', value: null),
  (id: 'deshi.projectInstructions', value: null),
  (id: 'deshi.livePlans', value: null),
];

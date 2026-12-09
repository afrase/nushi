import 'dart:convert';
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/settings/file_settings.dart';
import 'package:nushi/settings/settings.dart';

/// The one list of settings, which the daemon's tests read too.
List<Map<String, Object?>> _list() => [
  for (final e in jsonDecode(
    File('../internal/usersettings/list.json').readAsStringSync(),
  ) as List<Object?>)
    e! as Map<String, Object?>,
];

/// The prefs that are no settings of the file, each for its reason: a
/// new pref is one or the other, so it can't be left out by mistake.
final _notInTheFile = <Pref<Object?>>[
  // Kept state: what was open, where, how wide, in what order; ids,
  // paths and lists that grow as the app is used.
  showDetails, collapsedWidgets, widgetOrder, changeScopes, terminalChats,
  filesChats, fileTabsKept, filePlacesKept, fileFoldsKept, lastJiraSite,
  jiraGroupOrder, jiraCollapsed, jiraAssignee, githubCardOrder,
  githubCollapsed, githubHidden, githubOwners, mergeMethods, sidebarOrder,
  sidebarCollapsed, sidebarProjects, sidebarProject, projectTiles,
  sidebarChats, sidebarHidden, pinnedCollapsed, projectSorts,
  sidebarSections, recentModels, chatOpened, pinnedFiles, pullSeenComments,
  checksSeen, pickedPulls, paneWidths, usageRange, mcpFolded, settingsMoved,
  settingsSynced,
  dismissedUpdate, remoteResetToasted, whereYouWere, chatLooks, chatFolds,
  pullTabs, pullFiles, pullFolds, githubView, jiraView, scrollsKept,
  planCollapsed,
  // Options set from a menu or a pane, not a Settings row (a later step).
  changesFlat, diffUnified, filesIgnored, filesTree, previewTabs,
  indentGuides, scrollPastEnd, filesBlame, tabSize, filesTreeSide,
  sidebarGroupBy, sidebarSort, sidebarAscending, sidebarShows, wrapLines,
  githubTeamReviews, githubKnownRepos, githubDays,
  // Keys: keybindings.json's, a later step; the Vim keys, a later feature.
  shortcutKeys, vimBindings,
  // A grant: an allowed site reaches the local network (ADR 0094).
  localNetworkSites,
];

/// Whether two JSON values are alike, a number whole or not.
bool _same(Object? a, Object? b) => switch ((a, b)) {
  (final List<Object?> x, final List<Object?> y) =>
    x.length == y.length && x.indexed.every((e) => _same(e.$2, y[e.$1])),
  (final Map<Object?, Object?> x, final Map<Object?, Object?> y) =>
    x.length == y.length &&
        x.entries.every(
          (e) => y.containsKey(e.key) && _same(e.value, y[e.key]),
        ),
  _ => a == b,
};

void main() {
  final list = _list();
  final app = [
    for (final e in list)
      if (e['program'] == 'app') e,
  ];

  test('the app applies every app setting of the list, and no other', () {
    expect(
      [for (final s in appFileSettings) s.id],
      [for (final e in app) e['id']],
    );
  });

  test('the daemon applies every daemon setting of the list', () {
    expect(
      {for (final s in daemonFileSettings) s.id},
      {
        for (final e in list)
          if (e['program'] == 'daemon') e['id'],
      },
    );
  });

  test('every pref is a setting of the file or named as none', () {
    final inFile = {for (final s in appFileSettings) s.pref};
    expect(inFile.intersection(_notInTheFile.toSet()), isEmpty);
    expect({...inFile, ..._notInTheFile}, allPrefs.toSet());
  });

  test("each setting's old key and default are the list's", () {
    for (final (i, s) in appFileSettings.indexed) {
      final e = app[i];
      expect(s.pref.key, e['old'], reason: s.id);
      expect(
        _same(s.defaultValue, e['default']),
        isTrue,
        reason: '${s.id}: ${s.defaultValue} against ${e['default']}',
      );
    }
  });

  test('a value the list allows reads back as itself', () {
    for (final (i, s) in appFileSettings.indexed) {
      final e = app[i];
      final values = switch (e['type']) {
        'enum' => e['values']! as List<Object?>,
        'boolean' => [true, false],
        'number' => [e['minimum'], e['maximum']],
        'stringList' => [
          ['review-bot', 'lint-bot'],
        ],
        'stringMap' => [
          {'thread': 'Fix it here.'},
        ],
        _ => ['Iosevka'],
      };
      for (final v in values) {
        expect(_same(s.json(s.read(v)), v), isTrue, reason: '${s.id}: $v');
      }
    }
  });

  test('a value of the wrong type reads as the default', () {
    for (final s in appFileSettings) {
      for (final v in <Object?>[7.5, 'not one of them', const <Object?>[]]) {
        final read = s.json(s.read(v));
        if (_same(read, v)) continue;
        expect(
          _same(read, s.defaultValue),
          isTrue,
          reason: '${s.id}: $v read as $read',
        );
      }
    }
  });
}

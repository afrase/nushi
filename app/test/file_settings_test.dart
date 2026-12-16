import 'dart:convert';
import 'dart:io';

import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/github/github_findings_settings.dart';
import 'package:nushi/github/send_to_agent.dart';
import 'package:nushi/settings/file_settings.dart';
import 'package:nushi/settings/settings.dart';
import 'package:nushi/text/rune_limit.dart';

/// The one list of settings, which the daemon's tests read too.
List<Map<String, Object?>> _list() => [
  for (final e in jsonDecode(
    File('../internal/usersettings/list.json').readAsStringSync(),
  ) as List<Object?>)
    e! as Map<String, Object?>,
];

/// The prefs that are no settings of the file, by the kinds ADR 0166's
/// amendment of 2026-12-16 keeps out, each kind with its reason: every
/// other pref is a setting of the file, so a new one is one or the other
/// and can't be left out by mistake.
final _notInTheFile = <Pref<Object?>>[
  // Window layout: what shows where, how wide, scrolled how far, as a
  // window's size and place are kept.
  showDetails, sidebarHidden, paneWidths, collapsedWidgets, widgetOrder,
  whereYouWere, githubView, jiraView, scrollsKept,
  // Folds and dragged order: how the user left a list, not how Nushi
  // behaves.
  sidebarOrder, sidebarCollapsed, sidebarChats, sidebarSections,
  pinnedCollapsed, planCollapsed, mcpFolded, jiraGroupOrder, jiraCollapsed,
  githubCardOrder, githubCollapsed,
  // By chat or by pull request, forgotten with it.
  changeScopes, terminalChats, filesChats, fileTabsKept, filePlacesKept,
  fileFoldsKept, chatOpened, pinnedFiles, pullSeenComments, checksSeen,
  pickedPulls, chatLooks, chatFolds, pullTabs, pullFiles, pullFolds,
  // The projects: the folders added as one works, and the one the
  // sidebar is narrowed to, as tabs open are kept.
  sidebarProjects, sidebarProject,
  // A project's tile: it names an image stored in the data folder, which
  // a copied file would point at without bringing.
  projectTiles,
  // Last picks: the Jira site, a repository's merge method, the models.
  lastJiraSite, mergeMethods, recentModels,
  // Seen marks and the app's own bookkeeping: what was said or seen, the
  // system's login item as last seen, the file's own moves.
  dismissedUpdate, dreamSeen, remoteResetToasted, loginItemSeen,
  settingsMoved, settingsMovedLater,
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

  test("a field's limit is the list's, counted the same way", () {
    int max(String id) =>
        list.firstWhere((e) => e['id'] == id)['maxLength']! as int;
    expect(findingWordMax, max('github.reviewBots.logins'));
    expect(findingWordMax, max('github.reviewBots.headings'));
    expect(CardAsk.maxLength, max('github.replyCardAsks'));
    // Each code point counts, as Go's runes: a family emoji of five,
    // which the field would count as one, makes the ask too long.
    const family = '\u{1F468}\u200D\u{1F469}\u200D\u{1F467}';
    expect(CardAsk.plain('a' * (CardAsk.maxLength - 5) + family), isTrue);
    expect(CardAsk.plain('a' * (CardAsk.maxLength - 4) + family), isFalse);
    const limit = RuneLimit(3);
    TextEditingValue typed(String old, String next) => limit.formatEditUpdate(
      TextEditingValue(text: old),
      TextEditingValue(
        text: next,
        selection: TextSelection.collapsed(offset: next.length),
      ),
    );
    expect(typed('', 'ab\u{1F600}').text, 'ab\u{1F600}');
    expect(typed('', 'ab\u{1F600}c').text, 'ab\u{1F600}', reason: 'cut');
    expect(typed('ab\u{1F600}', 'ab\u{1F600}c').text, 'ab\u{1F600}');
    String field(String next) {
      var v = TextEditingValue(text: next);
      for (final f in findingWordsLimits) {
        v = f.formatEditUpdate(const TextEditingValue(text: 'review-bot'), v);
      }
      return v.text;
    }

    expect(field('review-bot, ${'x' * findingWordMax}'), endsWith('x'));
    expect(field('review-bot, ${'x' * 101}'), 'review-bot');
    expect(field('review\tbot'), 'reviewbot');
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
        'integer' => [
          for (final v in e['values']! as List<Object?>) int.parse('$v'),
        ],
        'boolean' => [true, false],
        'number' => [e['minimum'], e['maximum']],
        'stringList' when e['values'] is List<Object?> => [
          e['values'],
          (e['values']! as List<Object?>).take(1).toList(),
          const <Object?>[],
        ],
        'stringList' => [
          ['review-bot', 'lint-bot'],
        ],
        // A sort, then "ascending" for the other way.
        'stringListMap' when e['id'] == 'sidebar.projectSorts' => [
          {
            '/home/dev/garden': ['name', 'ascending'],
            '': ['updated'],
          },
        ],
        'stringListMap' => [
          {
            'github.com': ['octo-org', 'acme/tools'],
            'git.example.com': ['acme'],
          },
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

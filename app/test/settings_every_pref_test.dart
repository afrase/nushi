// Every preference in the settings file (ADR 0166's amendment of
// 2026-12-16): the menus' and panes' options join it as the rows' settings
// did, moved once from `app.json`, applied live from a hand edit, written
// from wherever they change, and kept in `app.json` alone with a daemon
// before `settingsAllApi`.
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/run_state.dart';
import 'package:nushi/settings/file_settings.dart';
import 'package:nushi/settings/settings.dart';
import 'package:nushi/settings/settings_file.dart';
import 'package:nushi/sidebar/arrangement.dart';
import 'package:nushi/usage/usage_range.dart';

import 'fake_daemon.dart';

/// The daemon's edits, as key, value and whether only where missing.
List<(String, String, bool)> _edits(FakeDaemon fake) => [
  for (final r in fake.settingsEdits)
    for (final e in r.edits) (e.key, e.value, e.ifMissing),
];

/// `app.json` as a release before these settings left it: the first move
/// and the 2026-12-15 one made.
Map<String, Object?> _keptBefore(Map<String, Object?> more) => {
  'settingsMoved': true,
  'settingsMovedLater': [
    for (final id in settingsAddedLater)
      if (!settingsOfAllApi.contains(id)) id,
  ],
  ...more,
};

/// Every pref as a launch with [kept] as `app.json` reads it.
void _launchWith(Map<String, Object?> kept) {
  for (final p in allPrefs) {
    p.readFrom(kept);
  }
  forgetRunState(); // as at launch: nothing changed yet
}

void main() {
  testWidgets("the menus' and panes' options are moved once more, only "
      'where the file has no key, never a default', (tester) async {
    _launchWith(
      _keptBefore({
        'filesTree': false,
        'wrap': false,
        'filesBlame': true,
        'filesIgnored': false, // its default: not sent
        'sidebarGroupBy': 'date',
        'sidebarShows': ['time', 'status'],
        'githubDays': 365,
        'githubHidden': {
          'github.com': ['octo/tools'],
          'git.example.com': <String>[], // nothing hidden: no line
        },
        'usageRange': 'quarter',
        'projectSorts': {
          '/home/dev/garden': {'sort': 'name', 'ascending': true},
        },
        'jiraAssignee': {
          'garden.example.net sprint': ['me'],
        },
      }),
    );
    final fake = FakeDaemon([])
      ..settingsValues['files.blame'] = 'false'; // by hand
    final d = await fake.connect(tester);
    await tester.pump();
    expect(_edits(fake).toSet(), {
      ('files.showTree', 'false', true),
      ('files.wordWrap', 'false', true),
      ('files.blame', 'true', true),
      ('sidebar.groupBy', '"date"', true),
      // In the menu's order, whatever order they were picked in.
      ('sidebar.rowShows', '["status","time"]', true),
      ('github.inbox.updatedWithinDays', '365', true),
      ('github.inbox.hidden', '{"github.com":["octo/tools"]}', true),
      ('usage.range', '"quarter"', true),
      (
        'sidebar.projectSorts',
        '{"/home/dev/garden":["name","ascending"]}',
        true,
      ),
      ('jira.lists.assignee', '{"garden.example.net sprint":["me"]}', true),
    });
    expect(filesBlame.value, isFalse, reason: "the file's own key wins");
    expect(filesTree.value, isFalse);
    expect(sidebarGroupBy.value, GroupBy.date);
    expect(sidebarShows.value, {RowPart.status, RowPart.time});
    expect(githubDays.value, 365);
    expect(usageRange.value, UsageRange.quarter);
    expect(
      settingsMovedLater.value,
      containsAll(settingsAddedLater.intersection(settingsOfAllApi)),
    );

    final again = fake.settingsEdits.length;
    d.dispose();
    final d2 = await fake.connect(tester);
    addTearDown(d2.dispose);
    await tester.pump();
    expect(fake.settingsEdits, hasLength(again), reason: 'once');
  });

  testWidgets('a hand edit applies at once; a change from a menu is written '
      'into the file', (tester) async {
    settingsMoved.value = true;
    final fake = FakeDaemon([]);
    final d = await fake.connect(tester);
    addTearDown(d.dispose);
    fake.settingsValues
      ..['files.showTree'] = 'false'
      ..['files.showIgnored'] = 'true'
      ..['files.wordWrap'] = 'false'
      ..['files.blame'] = 'true'
      ..['sidebar.groupBy'] = '"agent"'
      ..['sidebar.sortBy'] = '"name"'
      ..['sidebar.sortAscending'] = 'true'
      ..['sidebar.rowShows'] = '["branch","time"]'
      ..['github.inbox.teamReviews'] = 'true'
      ..['github.inbox.myFoldersOnly'] = 'true'
      ..['github.inbox.updatedWithinDays'] = '30.0'
      ..['github.inbox.hidden'] = '{"github.com": ["octo"]}'
      ..['github.inbox.owners'] = '{"git.example.com": ["acme"]}'
      ..['usage.range'] = '"month"'
      ..['sidebar.projectSorts'] =
          '{"/home/dev/garden": ["updated", "ascending"], '
          '"/home/dev/shed": ["ascending"]}'
      ..['jira.lists.assignee'] =
          '{"garden.example.net jql": ["person", "acct-7", "Rowan Hale"]}';
    fake.settingsChanged();
    await tester.pump();
    expect(filesTree.value, isFalse);
    expect(filesIgnored.value, isTrue);
    expect(wrapLines.value, isFalse);
    expect(filesBlame.value, isTrue);
    expect(sidebarGroupBy.value, GroupBy.agent);
    expect(sidebarSort.value, SortBy.name);
    expect(sidebarAscending.value, isTrue);
    expect(sidebarShows.value, {RowPart.branch, RowPart.time});
    expect(githubTeamReviews.value, isTrue);
    expect(githubKnownRepos.value, isTrue);
    expect(githubDays.value, 30, reason: '30.0 is 30');
    expect(githubHidden.value, {
      'github.com': ['octo'],
    });
    expect(githubOwners.value, {
      'git.example.com': ['acme'],
    });
    expect(usageRange.value, UsageRange.month);
    expect(projectSorts.value, {
      '/home/dev/garden': const ProjectSort(SortBy.updated, ascending: true),
    }, reason: "a list with no sort leaves the project on the sidebar's");
    expect(jiraAssignee.value, {
      'garden.example.net jql': ['person', 'acct-7', 'Rowan Hale'],
    });
    expect(fake.settingsEdits, isEmpty, reason: 'no echo is written back');

    // A project's own sort and a Jira list's filter, as their menus set
    // them.
    projectSorts.value = {'': const ProjectSort(SortBy.name)};
    jiraAssignee.value = {
      'garden.example.net sprint': ['none'],
    };
    await tester.pump(settingsWriteAfter);
    expect(_edits(fake), [
      ('sidebar.projectSorts', '{"":["name"]}', false),
      ('jira.lists.assignee', '{"garden.example.net sprint":["none"]}', false),
    ]);
    fake.settingsEdits.clear();

    // The Arrange menu's Show and Group by, as its rows set them.
    sidebarShows.toggle(RowPart.status);
    sidebarGroupBy.value = GroupBy.status;
    await tester.pump(settingsWriteAfter);
    expect(_edits(fake), [
      ('sidebar.groupBy', '"status"', false),
      ('sidebar.rowShows', '["status","branch","time"]', false),
    ]);
    expect(readSaved(), containsPair('sidebarGroupBy', 'status'));

    // Taken out, each is its default again.
    fake.settingsValues.clear();
    fake.settingsChanged();
    await tester.pump();
    expect(filesTree.value, isTrue);
    expect(wrapLines.value, isTrue);
    expect(sidebarGroupBy.value, GroupBy.project);
    expect(sidebarShows.value, defaultRowParts);
    expect(githubDays.value, 90);
    expect(githubHidden.value, isEmpty);
    expect(usageRange.value, UsageRange.week);

    // Nothing left hidden on a host is the default, which the daemon
    // writes as the key taken out.
    githubHidden.value = {'github.com': []};
    await tester.pump(settingsWriteAfter);
    expect(_edits(fake).last, ('github.inbox.hidden', '{}', false));
  });

  testWidgets('a daemon before them keeps them in app.json alone, and the '
      'earlier settings go through the file as before', (tester) async {
    _launchWith(_keptBefore({'filesTree': false}));
    final fake = FakeDaemon([])
      ..api = settingsAllApi - 1
      ..settingsValues['files.showTree'] = 'true'
      ..settingsValues['files.tabSize'] = '8';
    final d = await fake.connect(tester);
    addTearDown(d.dispose);
    await tester.pump();
    expect(d.settingsFile.live, isTrue);
    expect(fake.settingsEdits, isEmpty, reason: 'no later move');
    expect(filesTree.value, isFalse, reason: "app.json's");
    expect(tabSize.value, 8, reason: "the file's");
    expect(d.settingsFile.knows('files.showTree'), isFalse);
    expect(d.settingsFile.knows('files.tabSize'), isTrue);
    expect(settingsMovedLater.value, isNot(contains('files.showTree')));

    sidebarGroupBy.value = GroupBy.none;
    await tester.pump(settingsWriteAfter);
    await tester.pump();
    expect(fake.settingsEdits, isEmpty);
    expect(readSaved(), containsPair('sidebarGroupBy', 'none'));
  });
}

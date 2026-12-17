import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/main.dart';
import 'package:nushi/native/file_mode.dart';
import 'package:nushi/settings/kept_notices.dart';
import 'package:nushi/settings/kept_trouble.dart';
import 'package:nushi/settings/settings.dart';
import 'package:nushi/settings/settings_file.dart';

import 'fake_daemon.dart';
import 'harness.dart';

// A kept file that was set aside, or can't be read, is said once in the
// window, as a closable failure toast in plain words.

void main() {
  setUpAll(loadFonts);

  test('a file that doesn’t parse is noted set aside, with its copy’s '
      'name; one that can’t be read, unread', () {
    final dir = tempDir('kept-notices');
    final bad = File('${dir.path}/drafts.json')..writeAsStringSync('{');
    readKept(bad);
    final unread = File('${dir.path}/reviews.json')..writeAsStringSync('{}');
    Process.runSync('chmod', ['000', unread.path]);
    addTearDown(() => Process.runSync('chmod', ['600', unread.path]));
    expect(() => readKept(unread), throwsA(isA<FileSystemException>()));
    expect(() => readKept(unread), throwsA(isA<FileSystemException>()));

    final [aside, cant] = keptTroubles.value;
    expect(aside.file, 'drafts.json');
    expect(aside.kind, KeptTroubleKind.setAside);
    expect(aside.aside, startsWith('drafts.json.unreadable-'));
    expect(File('${dir.path}/${aside.aside}').readAsStringSync(), '{');
    expect(cant, (
      file: 'reviews.json',
      kind: KeptTroubleKind.unread,
      aside: null,
    ));
  });

  test('the words', () {
    expect(
      keptTroubleText((
        file: 'app.json',
        kind: KeptTroubleKind.setAside,
        aside: 'app.json.unreadable-2026-11-22T10-00-00.000000',
      )),
      'Nushi couldn’t read its settings file, so settings are back to their '
      'defaults. The old file is kept as '
      'app.json.unreadable-2026-11-22T10-00-00.000000.',
    );
    expect(
      keptTroubleText((
        file: 'app.json',
        kind: KeptTroubleKind.unread,
        aside: null,
      )),
      'Nushi can’t read its settings file, so changes to settings won’t be '
      'saved until it can.',
    );
    // The settings in settings.json: app.json keeps the window's state.
    expect(
      keptTroubleText((
        file: 'app.json',
        kind: KeptTroubleKind.setAside,
        aside: 'app.json.unreadable-2026-11-22T10-00-00.000000',
      ), settingsFile: true),
      'Nushi couldn’t read app.json, where it keeps the window’s state, so '
      'the window starts fresh. Your settings in settings.json are '
      'unchanged. The old file is kept as '
      'app.json.unreadable-2026-11-22T10-00-00.000000.',
    );
    expect(
      keptTroubleText((
        file: 'app.json',
        kind: KeptTroubleKind.unread,
        aside: null,
      ), settingsFile: true),
      'Nushi can’t read app.json, where it keeps the window’s state, so '
      'changes to the window won’t be saved until it can. Your settings in '
      'settings.json are unchanged.',
    );
    expect(
      keptTroubleText((
        file: 'drafts.json',
        kind: KeptTroubleKind.unread,
        aside: null,
      ), settingsFile: true),
      'Nushi can’t read its drafts file, so changes to drafts won’t be '
      'saved until it can.',
    );
    expect(
      keptTroubleText((
        file: 'reviews.json',
        kind: KeptTroubleKind.copiedAside,
        aside: 'reviews.json.unreadable-x',
      )),
      'Nushi couldn’t read some of its review comments file, so some review '
      'comments are missing. A copy of the file is kept as '
      'reviews.json.unreadable-x.',
    );
  });

  testWidgets('with a daemon before the settings file, app.json is still '
      'the settings file', (tester) async {
    final fake = FakeDaemon([])
      ..on(
        (input) => input is PingRequest
            ? PingResponse(apiVersion: settingsFileApi - 1)
            : null,
      );
    final d = await fake.connect(tester);
    noteKeptTrouble(
      'app.json',
      KeptTroubleKind.setAside,
      aside: 'app.json.unreadable-x',
    );
    await tester.pumpWidget(themed(const KeptNotices(child: SizedBox())));
    await tester.pump();
    expect(
      find.text(
        'Nushi couldn’t read its settings file, so settings are back to '
        'their defaults. The old file is kept as app.json.unreadable-x.',
      ),
      findsOneWidget,
    );
    await tester.pump(keptNoticeFor);
    await tester.pumpAndSettle();
    await closeView(tester, d);
  });

  for (final width in [1700.0, 720.0]) {
    testWidgets('each is said once, closable, at ${width.toInt()}', (
      tester,
    ) async {
      showDetails.value = false;
      noteKeptTrouble(
        'app.json',
        KeptTroubleKind.setAside,
        aside: 'app.json.unreadable-2026-11-22T10-00-00.000000',
      );
      final d = await openApp(
        tester,
        FakeDaemon([chat('c', 'claude', 'Fix the parser')]),
        size: Size(width, 900),
      );
      final setAside = find.textContaining(
        'Your settings in settings.json are unchanged.',
      );
      expect(setAside, findsOneWidget);
      expectTextInside(tester, width);
      await withRealShadows(
        tester,
        () => render(
          tester,
          find.byType(NushiApp),
          'kept_notice_${width.toInt()}',
        ),
      );

      // One noted later is said after it; the same again isn't.
      noteKeptTrouble('drafts.json', KeptTroubleKind.unread);
      noteKeptTrouble('app.json', KeptTroubleKind.setAside, aside: 'x');
      await tester.tap(find.byTooltip('Dismiss'));
      await tester.pumpAndSettle();
      expect(setAside, findsNothing);
      expect(
        find.text(
          'Nushi can’t read its drafts file, so changes to drafts won’t be '
          'saved until it can.',
        ),
        findsOneWidget,
      );
      await tester.pump(keptNoticeFor);
      await tester.pumpAndSettle();
      expect(find.textContaining('Nushi can'), findsNothing);
      await closeView(tester, d);
    }, variant: onMac);
  }
}

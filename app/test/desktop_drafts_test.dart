import 'dart:io';
import 'dart:typed_data';
import 'dart:ui' show AppExitResponse, AppLifecycleState, Size;

import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/app_log.dart';
import 'package:nushi/composer/desktop_drafts.dart';
import 'package:nushi/composer/local_drafts.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart' show Chat, ImageData;
import 'package:nushi/main.dart';
import 'package:nushi/motion/motion.dart';
import 'package:nushi/native/file_mode.dart';

import 'fake_daemon.dart';
import 'harness.dart';

ImageData _image(int byte) =>
    ImageData(mimeType: 'image/png', data: Uint8List.fromList([byte]));

void main() {
  late Directory data;
  setUp(() {
    data = tempDir('dd');
    appLog.client = null; // to its file, not an earlier test's daemon
  });

  // A launch on the folder as the last one left it.
  DesktopDrafts launch() {
    final drafts = DesktopDrafts(data.path)..load();
    addTearDown(drafts.close);
    return drafts;
  }

  Directory root() => Directory('${data.path}/local-drafts');
  Directory folderOf(LocalDraft d) => Directory('${root().path}/${d.id}');
  File recordOf(LocalDraft d) => File('${folderOf(d).path}/draft.json');
  Directory imagesOf(LocalDraft d) => Directory('${folderOf(d).path}/drafts');
  String logged() {
    final log = File(appLog.path);
    return log.existsSync() ? log.readAsStringSync() : '';
  }

  // What's on disk, as a store of its own reads it.
  Map<String, LocalDraft> onDisk() => {
    for (final d in LocalDrafts(data.path).load().drafts) d.id: d,
  };

  LocalDraft saved(DesktopDrafts drafts, String text) {
    final d = drafts.create()..draft.text.text = text;
    drafts.flush();
    return d;
  }

  testWidgets('two projects’ drafts save once each stops changing, and '
      'are back after a restart', (tester) async {
    final drafts = launch();
    final a = drafts.create()
      ..folder.value = '/projects/a'
      ..worktree.value = true
      ..agent.value = 'agent-a'
      ..model.value = 'model-a'
      ..effort.value = 'high'
      ..draft.text.text = 'First';
    final b = drafts.create()
      ..folder.value = '/projects/b'
      ..draft.images.value = [_image(1)];
    await tester.pump(Waits.save ~/ 2);
    expect(data.listSync(), isEmpty);
    b.agent.value = 'agent-b'; // its typing doesn't hold up the other's save
    await tester.pump(Waits.save ~/ 2);
    expect(onDisk().keys, [a.id]);
    await tester.pump(Waits.save ~/ 2);
    expect(drafts.failed.value, isEmpty);

    final was = recordOf(a).statSync().modified;
    final next = launch();
    await tester.pump(Waits.save);
    next.flush();
    expect(recordOf(a).statSync().modified, was);
    expect(next.drafts.value, hasLength(2));
    final a2 = next.drafts.value.firstWhere((d) => d.id == a.id);
    expect(a2.folder.value, '/projects/a');
    expect(a2.worktree.value, isTrue);
    expect(a2.agent.value, 'agent-a');
    expect(a2.model.value, 'model-a');
    expect(a2.effort.value, 'high');
    expect(a2.draft.text.text, 'First');
    final b2 = next.drafts.value.firstWhere((d) => d.id == b.id);
    expect(b2.folder.value, '/projects/b');
    expect(b2.agent.value, 'agent-b');
    expect(b2.draft.images.value.single.data, [1]);
  });

  testWidgets('a cleared draft goes at once, and one never saved writes '
      'nothing', (tester) async {
    final drafts = launch();
    final d = saved(drafts, 'typed');
    expect(onDisk().keys, [d.id]);
    d.draft.text.clear();
    expect(data.listSync(), isEmpty);

    d.draft.text.text = 'again';
    d.draft.text.clear();
    d.folder.value = '/projects/a';
    await tester.pump(Waits.save);
    drafts.flush();
    expect(data.listSync(), isEmpty);
    expect(drafts.drafts.value, [d]);
  });

  testWidgets('a discard cancels the save on its way', (tester) async {
    final drafts = launch();
    final kept = saved(drafts, 'kept');
    final d = saved(drafts, 'typed')..draft.text.text = 'typed more';
    drafts.discard(d);
    d.draft.text.text = 'late';
    await tester.pump(Waits.save);
    drafts
      ..flush()
      ..discard(d);
    expect(drafts.drafts.value, [kept]);
    expect(onDisk().keys, [kept.id]);
    expect(folderOf(d).existsSync(), isFalse);
  });

  testWidgets('a save that fails keeps the newest words for the next, and '
      'makes no second copy', (tester) async {
    final drafts = launch();
    final d = saved(drafts, 'before');
    final blocked = Directory('${recordOf(d).path}.tmp')..createSync();
    d.draft.text.text = 'secret words';
    d.draft.images.value = [_image(1)];
    await tester.pump(Waits.save);
    expect(drafts.failed.value, {d.id: LocalDraftFailure.save});
    expect(onDisk()[d.id]!.draft.text.text, 'before');
    expect(drafts.drafts.value, [d]);
    drafts.flush(); // fails again, said once
    expect(d.id.allMatches(logged()), hasLength(1));
    expect(logged(), isNot(contains('secret words')));
    expect(logged(), isNot(contains(data.path)));

    d.draft.text.text = 'after';
    blocked.deleteSync();
    drafts.retry();
    expect(drafts.failed.value, isEmpty);
    expect(onDisk().keys, [d.id]);
    expect(onDisk()[d.id]!.draft.text.text, 'after');
    expect(imagesOf(d).listSync(), hasLength(1));
  });

  test('clearing a draft whose first save failed takes its image too', () {
    final drafts = launch();
    final d = drafts.create();
    Directory('${recordOf(d).path}.tmp').createSync(recursive: true);
    d.draft.images.value = [_image(1)];
    drafts.flush();
    expect(drafts.failed.value, {d.id: LocalDraftFailure.save});
    expect(imagesOf(d).listSync(), hasLength(1));
    d.draft.images.clear();
    expect(imagesOf(d).existsSync(), isFalse);
    expect(drafts.failed.value, isEmpty);
  });

  test('a discard that fails is tried again', () {
    final drafts = launch();
    final linked = saved(drafts, 'linked');
    final link = Link(imagesOf(linked).path)..createSync(data.path);
    drafts.discard(linked); // refused: its record stays
    final d = drafts.create()..draft.images.value = [_image(1)];
    drafts.flush();
    setMode(imagesOf(d).path, 0x140);
    drafts.discard(d); // its record goes, its image can't
    expect(recordOf(d).existsSync(), isFalse);
    expect(imagesOf(d).listSync(), hasLength(1));
    const failure = LocalDraftFailure.discard;
    expect(drafts.failed.value, {linked.id: failure, d.id: failure});
    expect(drafts.drafts.value, isEmpty);

    setMode(imagesOf(d).path, 0x1c0);
    link.deleteSync();
    drafts.retry();
    expect(drafts.failed.value, isEmpty);
    expect(root().existsSync(), isFalse);
  }, skip: Platform.isWindows);

  test('a record another run wrote since is neither replaced nor '
      'removed', () {
    final drafts = launch();
    final d = saved(drafts, 'mine');
    final other = LocalDrafts(data.path);
    other.save(other.load().drafts.single..draft.text.text = 'theirs');
    d.draft.text.text = 'mine again';
    drafts
      ..flush()
      ..retry();
    expect(drafts.failed.value, {d.id: LocalDraftFailure.save});
    expect(d.draft.text.text, 'mine again');
    drafts
      ..discard(d)
      ..retry();
    expect(drafts.failed.value, {d.id: LocalDraftFailure.discard});
    expect(onDisk()[d.id]!.draft.text.text, 'theirs');
  });

  testWidgets('what can’t be read stays as it was, and a retry keeps '
      'what’s being written', (tester) async {
    final first = launch();
    final d = saved(first, 'whole');
    final imaged = first.create()..draft.images.value = [_image(1)];
    first.flush();
    final image = imagesOf(imaged).listSync().single..deleteSync();
    final whole = recordOf(d).readAsStringSync();
    recordOf(d).writeAsStringSync('{"secret words');

    final drafts = launch();
    expect(drafts.unread.value, [d.id]);
    expect(logged(), contains(d.id));
    expect(logged(), isNot(contains('secret words')));
    expect(logged(), isNot(contains(data.path)));
    final open = drafts.drafts.value.single..draft.text.text = 'typed since';
    await tester.pump(Waits.save);
    expect(
      recordOf(open).readAsStringSync(),
      contains(image.uri.pathSegments.last),
    );
    expect(recordOf(d).readAsStringSync(), '{"secret words');

    recordOf(d).writeAsStringSync(whole);
    open.draft.text.text = 'and more';
    drafts.retry();
    expect(drafts.unread.value, isEmpty);
    expect(drafts.drafts.value.map((d) => d.id), [open.id, d.id]);
    expect(drafts.drafts.value.first, same(open));
    expect(onDisk()[open.id]!.draft.text.text, 'and more');
  });

  test('a folder that can’t be listed is read by a later retry', () {
    final d = saved(launch(), 'kept');
    setMode(root().path, 0xc0);
    final drafts = launch();
    expect(drafts.loadFailed.value, isTrue);
    final made = saved(drafts, 'new');
    setMode(root().path, 0x1c0);
    drafts.retry();
    expect(drafts.loadFailed.value, isFalse);
    expect(drafts.drafts.value.map((d) => d.id), [made.id, d.id]);
    expect(onDisk(), hasLength(2));
  }, skip: Platform.isWindows);

  testWidgets('a retry finds a draft whose folder couldn’t be entered, and '
      'keeps one being written', (tester) async {
    final d = saved(launch(), 'kept');
    setMode(folderOf(d).path, 0);
    final drafts = launch();
    expect(drafts.drafts.value, isEmpty);
    final open = saved(drafts, 'saved')..draft.text.text = 'typed since';
    setMode(folderOf(d).path, 0x1c0);
    drafts.retry();
    expect(drafts.drafts.value.map((d) => d.id), [open.id, d.id]);
    expect(drafts.drafts.value.first, same(open));
    expect(open.draft.text.text, 'typed since');
    expect(onDisk()[open.id]!.draft.text.text, 'typed since');
    expect(onDisk()[d.id]!.draft.text.text, 'kept');
  }, skip: Platform.isWindows);

  testWidgets('an image that comes back is the draft’s again at the next '
      'launch, its edits kept', (tester) async {
    final first = launch();
    final id = (first.create()..draft.images.value = [_image(1)]).id;
    first.flush();
    final image = imagesOf(first.drafts.value.single).listSync().single;
    final name = image.uri.pathSegments.last;
    final away = image.renameSync('${data.path}/away.png') as File;

    final drafts = launch();
    final d = drafts.drafts.value.single..draft.text.text = 'typed since';
    away.copySync(image.path);
    drafts.retry();
    d.draft.text.text = 'and more';
    await tester.pump(Waits.save);
    expect(drafts.drafts.value, [d]);
    expect(d.missingImages.value, [name]);
    expect(d.draft.text.text, 'and more');
    final back = launch().drafts.value.single;
    expect(back.id, id);
    expect(back.missingImages.value, isEmpty);
    expect(back.draft.images.value.single.data, [1]);
    expect(back.draft.text.text, 'and more');
  });

  testWidgets('the app restores drafts after its first frame, beside one '
      'started before', (tester) async {
    final kept = saved(launch(), 'kept');
    viewport(tester, const Size(1700, 900));
    final daemon = await FakeDaemon([]).connect(tester);
    final drafts = DesktopDrafts(data.path);
    addTearDown(drafts.close);
    final early = saved(drafts, 'early')..draft.text.text = 'typed since';
    await tester.pumpWidget(NushiApp(daemon: daemon, localDrafts: drafts));
    expect(drafts.drafts.value, [early]); // the frame didn't wait for it
    await tester.pump(Duration.zero);
    expect(drafts.drafts.value.map((d) => d.id), [early.id, kept.id]);
    expect(drafts.drafts.value.last.draft.text.text, 'kept');
    expect(early.draft.text.text, 'typed since');
    await tester.pump(Waits.save);
    expect(onDisk()[early.id]!.draft.text.text, 'typed since');
    expect(onDisk()[kept.id]!.draft.text.text, 'kept');
    await closeView(tester, daemon);
  }, variant: onMac);

  testWidgets('going to the back, hiding and quitting save at once, and '
      'another chat or a lost daemon loses nothing', (tester) async {
    final fake = FakeDaemon([
      for (final id in ['c', 'd']) Chat(id: id, folder: '/x', agent: 'claude'),
    ]);
    viewport(tester, const Size(1700, 900));
    final daemon = await fake.connect(tester);
    daemon.select('c');
    final drafts = launch();
    await tester.pumpWidget(NushiApp(daemon: daemon, localDrafts: drafts));
    await tester.pumpAndSettle();
    final d = drafts.create();
    String? text() => onDisk()[d.id]?.draft.text.text;

    final binding = tester.binding;
    addTearDown(
      () => binding.handleAppLifecycleStateChanged(AppLifecycleState.resumed),
    );
    d.draft.text.text = 'one';
    binding.handleAppLifecycleStateChanged(AppLifecycleState.inactive);
    expect(text(), 'one');
    d.draft.text.text = 'two';
    binding.handleAppLifecycleStateChanged(AppLifecycleState.hidden);
    expect(text(), 'two');
    binding
      ..handleAppLifecycleStateChanged(AppLifecycleState.inactive)
      ..handleAppLifecycleStateChanged(AppLifecycleState.resumed);

    d.draft.text.text = 'three';
    daemon.select('d');
    await fake.restart(tester);
    expect(drafts.drafts.value, [d]);
    expect(d.draft.text.text, 'three');
    expect(text(), 'three');
    expect(daemon.chats.keys, ['c', 'd']);

    d.draft.text.text = 'four';
    final quit = binding.handleRequestAppExit();
    await tester.pumpAndSettle();
    expect(await quit, AppExitResponse.exit);
    expect(text(), 'four');
    await closeView(tester, daemon);
  }, variant: onMac);
}

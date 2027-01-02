import 'dart:async';
import 'dart:convert';
import 'dart:io';
import 'dart:typed_data';

import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/app_log.dart';
import 'package:nushi/composer/attached_files.dart';
import 'package:nushi/composer/desktop_drafts.dart';
import 'package:nushi/composer/first_send.dart';
import 'package:nushi/composer/local_drafts.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart' show ImageData;
import 'package:nushi/motion/motion.dart';
import 'package:nushi/native/file_mode.dart';

import 'harness.dart';

ImageData _image(int byte) =>
    ImageData(mimeType: 'image/png', data: Uint8List.fromList([byte]));

void main() {
  late Directory data;
  setUp(() {
    data = tempDir('fs');
    appLog.client = null; // to its file, not an earlier test's daemon
  });

  // A launch on the folder as the last one left it, crashed or quit.
  DesktopDrafts launch() {
    final drafts = DesktopDrafts(data.path)..load();
    addTearDown(drafts.close);
    return drafts;
  }

  Directory folderOf(LocalDraft d) =>
      Directory('${data.path}/local-drafts/${d.id}');
  File recordOf(LocalDraft d) => File('${folderOf(d).path}/draft.json');
  Directory block(LocalDraft d) =>
      Directory('${recordOf(d).path}.tmp')..createSync(recursive: true);

  // What's on disk, as a store of its own reads it.
  LocalDraft? onDisk(LocalDraft d) =>
      LocalDrafts(data.path)
          .load()
          .drafts
          .where((other) => other.id == d.id)
          .firstOrNull;

  LocalDraft written(DesktopDrafts drafts, [String text = 'Fix the search']) =>
      drafts.create()
        ..folder.value = '/projects/a'
        ..agent.value = 'agent-a'
        ..draft.text.text = text;

  testWidgets('a prepared Send is on disk with the draft before it returns, '
      'and back after a crash', (tester) async {
    const text = '  Fix 検索 😀\n\n/not a command \n';
    final drafts = launch();
    final d = written(drafts, text)
      ..worktree.value = true
      ..model.value = 'model-a'
      ..effort.value = 'high';
    final send = drafts.prepare(d)!;
    expect(send.requestId, matches(RegExp(r'^[0-9a-f]{32}$')));
    expect(send.requestId, isNot(d.id));
    expect(send.toJson(), {
      'requestId': send.requestId,
      'text': text,
      'folder': '/projects/a',
      'worktree': true,
      'agent': 'agent-a',
      'model': 'model-a',
      'effort': 'high',
    });
    expect(d.pendingSend, same(send));
    expect(drafts.failed.value, isEmpty);

    final was = recordOf(d).readAsStringSync();
    final next = launch();
    final back = next.drafts.value.single;
    expect(back.pendingSend!.toJson(), send.toJson());
    expect(back.draft.text.text, text);
    expect(next.prepare(back), isNull); // still pending

    await tester.pump(Waits.save); // no save left on its way
    expect(drafts.prepare(d), isNull);
    expect(d.pendingSend, same(send));
    expect(recordOf(d).readAsStringSync(), was);
  });

  testWidgets('what can’t go as plain text isn’t prepared, and still '
      'autosaves', (tester) async {
    final notes = File('${data.path}/notes.txt')..writeAsStringSync('hello');
    final reading = Completer<void>();
    final no = <String, void Function(LocalDraft)>{
      'blank': (d) => d.draft.text.text = ' \n',
      'no agent': (d) => d.agent.value = '',
      'image': (d) => d.draft.images.value = [_image(1)],
      'being read': (d) =>
          unawaited(d.draft.images.track(() => reading.future)),
      'file': (d) => d.draft.files.value = [AttachedFile.at(notes.path)],
      'reply': (d) =>
          d.draft.addReply((quote: 'said', text: 'why?', from: 'x')),
      'subagent': (d) => d.draft.toSubagent.value = ('call', 'type'),
      'mention': (d) => d.draft
        ..mentions.add('lib/a.dart')
        ..text.text = 'Fix @lib/a.dart',
    };
    final drafts = launch();
    for (final MapEntry(:key, :value) in no.entries) {
      final d = written(drafts);
      value(d);
      expect(drafts.prepare(d), isNull, reason: key);
      expect(d.pendingSend, isNull, reason: key);
      expect(folderOf(d).existsSync(), isFalse, reason: key);
    }
    expect(drafts.failed.value, isEmpty);
    await tester.pump(Waits.save);
    expect(LocalDrafts(data.path).load().drafts, hasLength(no.length - 1));
    reading.complete();
    await tester.pump();

    // A mention no longer in the text takes nothing away.
    final d = written(drafts)..draft.mentions.add('lib/a.dart');
    expect(drafts.prepare(d), isNotNull);

    final gone = written(drafts);
    drafts.discard(gone);
    expect(drafts.prepare(gone), isNull);
    expect(launch().prepare(d), isNull); // another store's
  });

  test('a missing image keeps a draft from being prepared', () {
    final first = launch();
    final d = written(first)..draft.images.value = [_image(1)];
    first.flush();
    Directory('${folderOf(d).path}/drafts').deleteSync(recursive: true);
    final drafts = launch();
    final back = drafts.drafts.value.single;
    expect(drafts.prepare(back), isNull);
    back.forgetMissingImage(back.missingImages.value.single);
    expect(drafts.prepare(back), isNotNull);
  });

  testWidgets('no edit, clear or discard takes a pending Send off the '
      'disk', (tester) async {
    final drafts = launch();
    final d = written(drafts);
    final send = drafts.prepare(d)!.toJson();
    Map<String, Object?>? kept() => onDisk(d)?.pendingSend?.toJson();

    d
      ..draft.text.text = 'Something else'
      ..folder.value = '/projects/b'
      ..agent.value = 'agent-b'
      ..draft.images.value = [_image(1)];
    await tester.pump(Waits.save);
    expect(onDisk(d)!.draft.text.text, 'Something else');
    expect(onDisk(d)!.agent.value, 'agent-b');
    expect(onDisk(d)!.draft.images.value, hasLength(1));
    expect(kept(), send);

    d.draft.images.clear();
    d.draft.text.clear();
    expect(d.isEmpty, isTrue);
    expect(onDisk(d)!.isEmpty, isTrue); // at once
    expect(kept(), send);

    drafts
      ..discard(d)
      ..flush()
      ..retry();
    expect(drafts.drafts.value, [d]);
    expect(drafts.failed.value, isEmpty);
    expect(kept(), send);

    // Nor after a restart, when it is empty from the start.
    final next = launch();
    final back = next.drafts.value.single..folder.value = '/projects/c';
    next
      ..flush()
      ..discard(back);
    expect(onDisk(d)!.folder.value, '/projects/c');
    expect(kept(), send);
  });

  test('the store refuses to discard a draft with a pending Send', () {
    final store = LocalDrafts(data.path);
    final d = store.create()
      ..agent.value = 'agent-a'
      ..draft.text.text = 'Fix the search';
    final send = store.prepare(d)!;
    expect(() => store.discard(d), throwsStateError);
    expect(onDisk(d)!.pendingSend!.requestId, send.requestId);
    expect(store.resolve(d, send.requestId), isTrue);
    store.discard(d);
    expect(data.listSync(), isEmpty);
  });

  testWidgets('a prepare that can’t be written leaves no Send pending and '
      'keeps the edits', (tester) async {
    final drafts = launch();
    final d = written(drafts, 'before');
    drafts.flush();
    final was = recordOf(d).readAsStringSync();
    final blocked = block(d);
    d.draft.text.text = 'after';
    expect(drafts.prepare(d), isNull);
    expect(d.pendingSend, isNull);
    expect(d.draft.text.text, 'after');
    expect(drafts.failed.value, {d.id: LocalDraftFailure.save});
    expect(recordOf(d).readAsStringSync(), was);

    blocked.deleteSync();
    drafts.retry(); // saves the edits, not a Send nobody was told of
    expect(drafts.failed.value, isEmpty);
    expect(onDisk(d)!.draft.text.text, 'after');
    expect(onDisk(d)!.pendingSend, isNull);
    expect(drafts.prepare(d)!.text, 'after');
    expect(onDisk(d)!.pendingSend!.text, 'after');
  });

  test('a record another run wrote since isn’t replaced by a Send', () {
    final drafts = launch();
    final d = written(drafts);
    drafts.flush();
    final other = LocalDrafts(data.path);
    other.save(other.load().drafts.single..draft.text.text = 'theirs');
    expect(drafts.prepare(d), isNull);
    expect(drafts.failed.value, {d.id: LocalDraftFailure.save});
    expect(onDisk(d)!.draft.text.text, 'theirs');
    expect(onDisk(d)!.pendingSend, isNull);
  });

  testWidgets('only its own ID resolves a Send, and newer edits stay', (
    tester,
  ) async {
    final drafts = launch();
    final d = written(drafts);
    final first = drafts.prepare(d)!.requestId;
    final was = recordOf(d).readAsStringSync();
    d.draft.text.text = 'typed since';
    for (final stale in ['', d.id, '0' * 32]) {
      expect(drafts.resolve(d, stale), isFalse);
    }
    expect(d.pendingSend!.requestId, first);
    expect(recordOf(d).readAsStringSync(), was);

    expect(drafts.resolve(d, first), isTrue);
    expect(d.pendingSend, isNull);
    expect(onDisk(d)!.draft.text.text, 'typed since'); // not 500 ms later
    final record = jsonDecode(recordOf(d).readAsStringSync()) as Map;
    expect(record, isNot(contains('pendingSend'))); // older builds open it
    await tester.pump(Waits.save);

    // A late answer to the first leaves the second alone.
    final second = drafts.prepare(d)!.requestId;
    expect(second, isNot(first));
    expect(drafts.resolve(d, first), isFalse);
    expect(onDisk(d)!.pendingSend!.requestId, second);
    expect(drafts.failed.value, isEmpty);
  });

  test('resolving a cleared draft removes its record', () {
    final drafts = launch();
    final d = written(drafts);
    final id = drafts.prepare(d)!.requestId;
    d.draft.text.clear();
    final next = launch();
    final back = next.drafts.value.single;
    expect(next.resolve(back, id), isTrue);
    expect(data.listSync(), isEmpty);
    expect(next.drafts.value, [back]);
    back.draft.text.text = 'next';
    next.flush();
    expect(onDisk(back)!.draft.text.text, 'next');
  });

  test('a resolve that can’t be written keeps the Send for another try', () {
    final drafts = launch();
    final d = written(drafts);
    final id = drafts.prepare(d)!.requestId;
    final blocked = block(d);
    d.draft.text.text = 'typed since';
    expect(drafts.resolve(d, id), isFalse);
    expect(d.pendingSend!.requestId, id);
    expect(onDisk(d)!.pendingSend!.requestId, id);
    expect(drafts.failed.value, {d.id: LocalDraftFailure.save});

    blocked.deleteSync();
    drafts.retry(); // the edits, the Send still pending
    expect(drafts.failed.value, isEmpty);
    expect(onDisk(d)!.draft.text.text, 'typed since');
    expect(onDisk(d)!.pendingSend!.requestId, id);
    expect(drafts.resolve(d, id), isTrue);
    expect(onDisk(d)!.pendingSend, isNull);
  });

  test('a Send whose record is gone stays resolved if the cleanup fails', () {
    final drafts = launch();
    final d = written(drafts);
    final id = drafts.prepare(d)!.requestId;
    d.draft.images.value = [_image(1)];
    drafts.flush();
    // Emptied without the save that would sweep the image first.
    final images = Directory('${folderOf(d).path}/drafts');
    setMode(images.path, 0x140);
    d.draft.images.clear();
    d.draft.text.clear();
    expect(drafts.resolve(d, id), isTrue);
    expect(d.pendingSend, isNull);
    expect(recordOf(d).existsSync(), isFalse);
    expect(drafts.failed.value, {d.id: LocalDraftFailure.save});

    setMode(images.path, 0x1c0);
    drafts.flush();
    expect(drafts.failed.value, isEmpty);
    expect(data.listSync(), isEmpty);
  }, skip: Platform.isWindows);

  test('a pending Send that isn’t whole leaves the record unread', () {
    final store = LocalDrafts(data.path);
    final good = store.create()
      ..agent.value = 'agent-a'
      ..draft.text.text = 'Fix the search';
    final send = store.prepare(good)!.toJson();
    final json = jsonDecode(recordOf(good).readAsStringSync()) as Map;
    final bad = <String, String>{};
    for (final pending in [
      null,
      'sent',
      <String, Object?>{},
      {...send}..remove('effort'),
      {...send, 'newer': 1},
      {...send, 'worktree': 'yes'},
      {...send, 'text': ' \n'},
      {...send, 'agent': ''},
      {...send, 'requestId': 'A' * 32},
      {...send, 'requestId': '${'0' * 32}\n'},
    ]) {
      final d = store.create();
      folderOf(d).createSync();
      final text = jsonEncode({...json, 'pendingSend': pending});
      recordOf(d).writeAsStringSync(text);
      bad[d.id] = text;
    }
    expect(() => FirstSend.fromJson(null), throwsFormatException);

    final drafts = launch();
    expect(drafts.drafts.value.single.id, good.id);
    expect(drafts.unread.value, unorderedEquals(bad.keys));
    drafts
      ..flush()
      ..retry();
    for (final MapEntry(:key, :value) in bad.entries) {
      final record = File('${data.path}/local-drafts/$key/draft.json');
      expect(record.readAsStringSync(), value);
    }
  });
}

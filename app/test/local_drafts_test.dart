import 'dart:convert';
import 'dart:io';
import 'dart:typed_data';

import 'package:flutter/widgets.dart' show TextSelection;
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/composer/attached_files.dart';
import 'package:nushi/composer/drafts_mac.dart';
import 'package:nushi/composer/local_drafts.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart' show ImageData;

import 'harness.dart';

ImageData _image(int byte, {String type = 'image/png'}) =>
    ImageData(mimeType: type, data: Uint8List.fromList([byte]));

void main() {
  late Directory data;
  late LocalDrafts store;
  setUp(() {
    data = tempDir('ld');
    store = LocalDrafts(data.path);
  });

  Directory folderOf(LocalDraft d) =>
      Directory('${data.path}/local-drafts/${d.id}');
  File recordOf(LocalDraft d) => File('${folderOf(d).path}/draft.json');
  List<File> imagesOf(LocalDraft d) =>
      Directory('${folderOf(d).path}/drafts').listSync().cast<File>();

  // What the next launch finds.
  LoadedDrafts relaunch() => LocalDrafts(data.path).load();

  LocalDraft saved(String text, {List<ImageData> images = const []}) {
    final d = store.create()..draft.text.text = text;
    d.draft.images.value = images;
    store.save(d);
    return d;
  }

  test('two drafts for two projects are back after a restart', () {
    final notes = File('${data.path}/notes.txt')..writeAsStringSync('hello');
    final a = store.create()
      ..folder.value = '/projects/a'
      ..worktree.value = true
      ..agent.value = 'agent-a'
      ..model.value = 'model-a'
      ..effort.value = 'high'
      ..draft.text.text = 'Fix @lib/a.dart'
      ..draft.text.selection = const TextSelection(
        baseOffset: 1,
        extentOffset: 3,
      )
      ..draft.mentions.add('lib/a.dart');
    a.draft.images.value = [_image(1), _image(2, type: 'image/jpeg')];
    a.draft.files.value = [AttachedFile.at(notes.path)];
    store.save(a);
    final b = store.create()
      ..folder.value = '/projects/b'
      ..draft.text.text = 'Second';
    store.save(b);

    final (:drafts, :unread) = relaunch();
    expect(unread, isEmpty);
    expect(drafts.map((d) => d.id), unorderedEquals([a.id, b.id]));
    final a2 = drafts.firstWhere((d) => d.id == a.id);
    expect(a2.folder.value, '/projects/a');
    expect(a2.worktree.value, isTrue);
    expect(a2.agent.value, 'agent-a');
    expect(a2.model.value, 'model-a');
    expect(a2.effort.value, 'high');
    expect(a2.draft.text.text, 'Fix @lib/a.dart');
    expect(a2.draft.text.selection.baseOffset, 1);
    expect(a2.draft.text.selection.extentOffset, 3);
    expect(a2.draft.mentions, {'lib/a.dart'});
    expect(a2.draft.images.value.map((i) => i.data), [
      [1],
      [2],
    ]);
    expect(a2.draft.files.value.single.path, notes.path);
    final b2 = drafts.firstWhere((d) => d.id == b.id);
    expect(b2.folder.value, '/projects/b');
    expect(b2.worktree.value, isFalse);
    expect(b2.draft.text.text, 'Second');

    // Only the user's, and the linked file isn't copied.
    expect(folderOf(a).parent.statSync().modeString(), 'rwx------');
    expect(folderOf(a).statSync().modeString(), 'rwx------');
    expect(recordOf(a).statSync().modeString(), 'rw-------');
    expect(imagesOf(a), hasLength(2));
    for (final f in imagesOf(a)) {
      expect(f.statSync().modeString(), 'rw-------');
    }
  }, skip: Platform.isWindows);

  test('another destination keeps the message and attachments', () {
    final d = saved('Keep me', images: [_image(1)])
      ..folder.value = ''
      ..agent.value = 'agent-b';
    store.save(d);
    final back = relaunch().drafts.single;
    expect(back.id, d.id);
    expect(back.agent.value, 'agent-b');
    expect(back.draft.text.text, 'Keep me');
    expect(back.draft.images.value.single.data, [1]);
  });

  test('a blank draft is never kept, and clearing one removes it', () {
    final d = store.create()
      ..folder.value = '/projects/a'
      ..model.value = 'model-a'
      ..draft.text.text = ' \n';
    store.save(d);
    expect(data.listSync(), isEmpty);

    d.draft.images.value = [_image(1)]; // an attachment alone counts
    store.save(d);
    expect(relaunch().drafts.single.draft.images.value, hasLength(1));

    d.draft.images.clear();
    store.save(d);
    expect(data.listSync(), isEmpty);

    d.draft.text.text = 'again';
    store.save(d);
    expect(relaunch().drafts.single.draft.text.text, 'again');
  });

  test('a discard takes only its own draft, and a late save doesn’t bring '
      'it back', () {
    final a = saved('a', images: [_image(1)]);
    final b = saved('b', images: [_image(2)]);
    store
      ..discard(a)
      ..save(a);
    expect(folderOf(a).existsSync(), isFalse);
    final back = relaunch().drafts.single;
    expect(back.id, b.id);
    expect(back.draft.images.value.single.data, [2]);
  });

  test('a save that fails leaves what was kept', () {
    final d = saved('before', images: [_image(1)]);
    final was = recordOf(d).readAsStringSync();
    final blocked = Directory('${recordOf(d).path}.tmp')..createSync();
    d.draft.text.text = 'after';
    d.draft.images.clear();
    expect(() => store.save(d), throwsA(isA<FileSystemException>()));
    expect(recordOf(d).readAsStringSync(), was);
    expect(imagesOf(d), hasLength(1));

    blocked.deleteSync();
    store.save(d);
    expect(relaunch().drafts.single.draft.text.text, 'after');
    expect(Directory('${folderOf(d).path}/drafts').existsSync(), isFalse);
  });

  test('a file left where a save writes first is replaced, not written '
      'into', () {
    final a = saved('a');
    final b = saved('b');
    final tmp = File('${recordOf(a).path}.tmp')..writeAsStringSync('cut sh');
    a.draft.text.text = 'a again';
    store.save(a);
    expect(tmp.existsSync(), isFalse);

    if (!Platform.isWindows) {
      final was = recordOf(b).readAsStringSync();
      final ln = Process.runSync('ln', [recordOf(b).path, tmp.path]);
      expect(ln.exitCode, 0);
      a.draft.text.text = 'a once more';
      store.save(a);
      expect(recordOf(b).readAsStringSync(), was);
    }
    expect(
      relaunch().drafts.map((d) => d.draft.text.text),
      unorderedEquals([a.draft.text.text, 'b']),
    );
  });

  test('an image that can’t be kept fails the save', () {
    final d = saved('before');
    final was = recordOf(d).readAsStringSync();
    d.draft.images.value = [_image(1), _image(2, type: r'image/..\x')];
    expect(() => store.save(d), throwsArgumentError);
    expect(folderOf(d).listSync(), hasLength(1)); // not the first either

    d.draft.images.value = [_image(1)];
    final blocked = File('${folderOf(d).path}/drafts')..createSync();
    expect(() => store.save(d), throwsA(isA<FileSystemException>()));
    expect(recordOf(d).readAsStringSync(), was);
    blocked.deleteSync();
    store.save(d);
    expect(relaunch().drafts.single.draft.images.value, hasLength(1));
  });

  test('a record this build can’t read whole is left as it is', () {
    final good = saved('good');
    final json = jsonDecode(recordOf(good).readAsStringSync()) as Map;
    String withDraft(Map<String, Object?> more) => jsonEncode({
      ...json,
      'draft': {...json['draft'] as Map, ...more},
    });
    final bad = <String, String>{};
    for (final text in [
      '{"draft": ',
      jsonEncode({...json, 'newer': 1}),
      jsonEncode({...json, 'folder': 5}),
      withDraft({'newer': 1}),
      withDraft({
        'images': ['../../../notes.png'],
      }),
      withDraft({
        'mentions': ['a', 5],
      }),
    ]) {
      final d = store.create();
      folderOf(d).createSync();
      recordOf(d).writeAsStringSync(text);
      bad[d.id] = text;
    }
    final other = File('${data.path}/local-drafts/other/draft.json')
      ..createSync(recursive: true)
      ..writeAsStringSync(jsonEncode(json));

    final next = LocalDrafts(data.path);
    final (:drafts, :unread) = next.load();
    expect(unread, unorderedEquals(bad.keys));
    next.discard(drafts.single);
    for (final MapEntry(:key, :value) in bad.entries) {
      final record = File('${data.path}/local-drafts/$key/draft.json');
      expect(record.readAsStringSync(), value);
    }
    expect(other.existsSync(), isTrue);
  });

  test('a file that has only its bytes fails the save', () {
    final d = saved('before');
    final was = recordOf(d).readAsStringSync();
    d.draft.files.value = [
      AttachedFile(name: 'notes.txt', size: 1, data: Uint8List(1)),
    ];
    d.draft.images.value = [_image(1)];
    expect(() => store.save(d), throwsArgumentError);
    expect(recordOf(d).readAsStringSync(), was);
    expect(folderOf(d).listSync(), hasLength(1));
  });

  test('a store refuses another store’s draft', () {
    final d = saved('mine');
    final elsewhere = LocalDrafts('${data.path}/elsewhere');
    for (final other in [elsewhere, LocalDrafts(data.path)..load()]) {
      expect(() => other.save(d), throwsArgumentError);
      expect(() => other.discard(d), throwsArgumentError);
    }
    expect(relaunch().drafts.single.draft.text.text, 'mine');
  });

  test('a record written since by another run isn’t replaced or '
      'removed', () {
    final d = saved('mine', images: [_image(1)]);
    final other = LocalDrafts(data.path);
    final theirs = other.load().drafts.single..draft.text.text = 'theirs';
    other.save(theirs);

    d.draft.text.text = 'mine again';
    expect(() => store.save(d), throwsA(isA<FileSystemException>()));
    expect(() => store.discard(d), throwsA(isA<FileSystemException>()));
    final back = relaunch().drafts.single;
    expect(back.draft.text.text, 'theirs');
    expect(back.draft.images.value.single.data, [1]);

    const unreadable = [0xff, 0x7b];
    recordOf(d).writeAsBytesSync(unreadable);
    theirs.draft.text.clear();
    theirs.draft.images.clear();
    expect(() => other.save(theirs), throwsA(isA<FileSystemException>()));
    expect(() => other.discard(theirs), throwsA(isA<FileSystemException>()));
    expect(recordOf(d).readAsBytesSync(), unreadable);
    expect(imagesOf(d), hasLength(1));
  });

  test('a draft another run discarded isn’t brought back', () {
    final d = saved('mine', images: [_image(1)]);
    final other = LocalDrafts(data.path);
    other.discard(other.load().drafts.single);
    expect(() => store.save(d), throwsA(isA<FileSystemException>()));
    expect(data.listSync(), isEmpty);
    store.discard(d); // nothing left to take
  });

  test('no link is followed out of the store', () {
    final outside = Directory('${data.path}/outside')..createSync();
    final theirs = File('${outside.path}/1-0.png')..writeAsBytesSync([9]);

    final whole = saved('whole');
    folderOf(whole).renameSync('${outside.path}/whole');
    Link(folderOf(whole).path).createSync('${outside.path}/whole');
    final record = saved('record');
    recordOf(record).renameSync('${outside.path}/record.json');
    Link(recordOf(record).path).createSync('${outside.path}/record.json');
    final images = saved('images');
    Link('${folderOf(images).path}/drafts').createSync(outside.path);
    final image = saved('image', images: [_image(1)]);
    final name = imagesOf(image).single.path;
    File(name).deleteSync();
    Link(name).createSync(theirs.path);

    final (:drafts, :unread) = relaunch();
    expect(drafts, isEmpty);
    expect(unread, unorderedEquals([record.id, images.id, image.id]));
    for (final d in [whole, record, images, image]) {
      d.draft.text.text = 'changed';
      expect(() => store.save(d), throwsA(isA<FileSystemException>()));
    }
    expect(recordOf(image).readAsStringSync(), isNot(contains('changed')));
    for (final d in [whole, record, images]) {
      expect(() => store.discard(d), throwsA(isA<FileSystemException>()));
    }
    store.discard(image);
    expect(theirs.readAsBytesSync(), [9]);
    for (final f in ['record.json', 'whole/draft.json']) {
      final text = File('${outside.path}/$f').readAsStringSync();
      expect(text, isNot(contains('changed')));
    }
  }, skip: Platform.isWindows);

  test('a missing image keeps its name and place until it’s let go', () {
    final d = saved('', images: [for (var i = 0; i < 4; i++) _image(i)]);
    final files = imagesOf(d)..sort((a, b) => a.path.compareTo(b.path));
    final gone = [files[0], files[2]];
    final names = [for (final f in gone) f.uri.pathSegments.last];
    final away = [
      for (final (i, f) in gone.indexed) f.renameSync('${data.path}/$i'),
    ];
    final next = LocalDrafts(data.path);
    final back = next.load().drafts.single;
    expect(back.missingImages.value, names);
    back.folder.value = '/projects/b';
    next.save(back);
    for (final (i, f) in away.indexed) {
      f.copySync(gone[i].path);
    }
    expect(relaunch().drafts.single.draft.images.value.map((i) => i.data), [
      for (var i = 0; i < 4; i++) [i],
    ]);

    back.draft.images.clear(); // the missing ones still count
    next.save(back);
    expect(imagesOf(d), hasLength(2));
    names.forEach(back.forgetMissingImage);
    next.save(back);
    expect(folderOf(d).existsSync(), isFalse);
  });

  test('a cleanup takes only images the store made', () {
    final d = saved('a', images: [_image(1)]);
    final images = '${folderOf(d).path}/drafts';
    final cut = File('$images/5-0.png')..writeAsBytesSync([5]);
    final tmp = File('$images/6-0.png.tmp')..writeAsBytesSync([6]);
    final unknown = File('$images/from-elsewhere.png')..writeAsBytesSync([7]);
    store.save(d);
    expect(cut.existsSync(), isFalse);
    expect(tmp.existsSync(), isFalse);
    expect(imagesOf(d), hasLength(2));
    store.discard(d);
    expect(imagesOf(d).single.path, unknown.path);
    final (:drafts, :unread) = relaunch();
    expect(drafts, isEmpty);
    expect(unread, isEmpty);
  });

  test('chat drafts and these never touch each other’s files', () async {
    final chats = DraftFiles(data.path);
    await chats.load();
    final name = chats.keepImage(_image(3))!;
    await chats.save({
      'c': {
        'text': 'chat',
        'images': [name],
      },
    });
    final was = File('${data.path}/drafts.json').readAsStringSync();
    final d = saved('local', images: [_image(1)]);

    // As an older build does, which knows only the chats'.
    final older = DraftFiles(data.path);
    expect((await older.load()).keys, ['c']);
    await older.save({});
    expect(relaunch().drafts.single.draft.images.value, hasLength(1));

    final again = chats.keepImage(_image(4))!;
    File('${data.path}/drafts.json').writeAsStringSync(was);
    store.discard(d);
    expect(File('${data.path}/drafts.json').readAsStringSync(), was);
    expect(chats.image(again)?.data, [4]);
  });
}

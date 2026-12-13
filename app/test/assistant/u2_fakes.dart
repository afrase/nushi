import 'dart:async';
import 'dart:convert';

import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';

import '../fake_daemon.dart';

// The Memory page's states (beta 2's U2) on FakeDaemon: the assistant's
// home as its files list reads it. Invented data only.

/// `MEMORY.md` in the invented home: a heading and six lines.
const memoryText =
    '# Memory\n\n'
    '- Works on Atlas, a scheduling app, with Dana, Ben and Cai.\n'
    '- Morning meetings start at 10:00.\n'
    '- Prefers short answers, opinion first.\n'
    '- Dana runs onboarding; wants numbers weekly.\n'
    '- Cai leads hiring.\n'
    '- Ben is on call from 2 to 6 November.\n';

/// The home's folders as WatchChatFolder lists them, by path.
FolderListing _listing(String path, List<String> files) => FolderListing(
  path: path,
  entries: [for (final f in files) FolderEntry(name: f, kind: 'file')],
);

/// The Memory page's sides of [FakeDaemon].
extension U2Fakes on FakeDaemon {
  /// Fills the assistant's home: `MEMORY.md` ([memory], none when null),
  /// `memory/`'s [topics] and `journal/`'s [days] (file names), each with
  /// a line or two, and `SOUL.md`. The folders are listed by a watch that
  /// stays open until the test ends.
  void memoryHome({
    String? memory = memoryText,
    List<String> topics = const ['atlas.md', 'people.md'],
    List<String> days = const ['2026-10-27.md', '2026-10-28.md'],
  }) {
    files['MEMORY.md'] = memory == null ? null : utf8.encode(memory);
    files['SOUL.md'] = utf8.encode('# About me\n\nMika, who keeps a garden.\n');
    for (final t in topics) {
      files['memory/$t'] = utf8.encode('# ${t.split('.').first}\n\nNotes.\n');
    }
    for (final d in days) {
      files['journal/$d'] = utf8.encode('# $d\n\nWatered the ferns.\n');
    }
    final listings = {'memory': topics, 'journal': days};
    final was = streams;
    streams = (input) {
      if (input case WatchChatFolderRequest(:final path)
          when listings.containsKey(path)) {
        final c = StreamController<WatchChatFolderResponse>()
          ..add(
            WatchChatFolderResponse(folders: [_listing(path, listings[path]!)]),
          );
        addTearDown(c.close);
        return c.stream;
      }
      return was?.call(input);
    };
  }
}

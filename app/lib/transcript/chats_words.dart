/// The words of the rows and permission cards of the tools that change
/// several chats at once (ADR 0174).
library;

import 'package:nushi/preview/preview.dart' show baseName;
import 'package:nushi/text/plain_text.dart' show capital;
import 'package:nushi/transcript/chats_call.dart';

/// Whether a call's words say what it did, is doing, or was asked or tried
/// to do.
enum Said { did, doing, tried }

/// What names the chats of a call: [titleOf], a chat's title now (null for
/// one the app doesn't have), [self], the id of the chat whose transcript
/// the call is in, and [own], of the one a call that names none is for:
/// the same, but for a side chat's the chat it's beside. Both '' when not
/// known.
class ChatNames {
  const new(this.titleOf, {this.self = '', this.own = ''});

  final String? Function(String id) titleOf;
  final String self;
  final String own;

  /// Chat [id]'s name in a row, [title] the one its answer gave.
  String of(String id, [String title = '']) =>
      id == self ? 'this chat' : _some(titleOf(id)) ?? _some(title) ?? 'a chat';
}

String? _some(String? s) => s == null || s.isEmpty ? null : s;

/// The most names a line gives before it counts the rest.
const _most = 3;

/// [n] and what they are, "1 chat", "12 chats".
String _count(int n, [String what = 'chat']) => '$n $what${n == 1 ? '' : 's'}';

/// [names], "A, B and 4 more" past [_most].
String _names(List<String> names) => names.length <= _most
    ? names.join(', ')
    : '${names.take(_most).join(', ')} and ${names.length - _most} more';

/// The chats [call] is about: those it changed, once it has answered, the
/// unread first, but for the calling chat it archives later; else those it
/// names, [ChatNames.own] when it names none; and none when that isn't known
/// ([ChatsCall.unnamed]). Each with the title its answer gave.
List<(String, String)> chatsOf(ChatsCall call, ChatNames names) {
  final done = [
    for (final c in call.done)
      if (!c.later || call.tool == 'chats_update') c,
  ];
  return done.isNotEmpty
      ? [
          for (final unread in [true, false])
            for (final c in done)
              if (c.unread == unread) (c.id, c.title),
        ]
      : call.unnamed
      ? const []
      : call.ids.isEmpty
      ? [(names.own, '')]
      : [for (final id in call.ids) (id, '')];
}

/// Whether [call] only archives the chat it was called in, which goes as
/// the turn ends.
bool archivesItself(ChatsCall call, ChatNames names) =>
    call.tool == 'chats_archive' &&
    !call.back &&
    !call.unnamed &&
    (call.done.isNotEmpty
        ? call.done.every((c) => c.later)
        : chatsOf(call, names).every((c) => c.$1 == names.self));

/// What a change says before a chat's name (done, doing and asked to do)
/// and after it.
typedef _Phrase = ((String, String, String), String);

/// [change] in a list of several, "pinned" or "colored amber".
String _listed(_Phrase change, Said said) {
  final (verbs, tail) = change;
  final verb = _said(verbs, said).toLowerCase();
  return tail.isEmpty ? verb : '$verb $tail';
}

/// The changes [call] made, or was asked for before it answered. A chat in
/// both halves of the answer changed only in part: what of it did is what
/// has a value before, and a stop, which has none, where nothing else does.
List<_Phrase> _changes(ChatsCall call) {
  final left = {for (final l in call.left) l.id};
  bool made(String key) =>
      call.done.isEmpty ||
      call.done.any(
        (c) =>
            !left.contains(c.id) ||
            (key == 'stop' ? c.was.isEmpty : c.was.contains(key)),
      );
  final on = [
    if (call.model.isNotEmpty && made('model')) 'on ${call.model}',
    if (call.effort.isNotEmpty && made('effort')) 'at ${call.effort} effort',
  ].join(' ');
  return [
    if (call.stop && made('stop')) (('Stopped', 'Stopping', 'Stop'), ''),
    if (call.pinned != null && made('pinned'))
      if (call.pinned!)
        (('Pinned', 'Pinning', 'Pin'), '')
      else
        (('Unpinned', 'Unpinning', 'Unpin'), ''),
    if (call.color.isNotEmpty && made('color'))
      if (call.color == 'none')
        (
          ('Took the color off', 'Taking the color off', 'Take the color off'),
          '',
        )
      else
        (('Colored', 'Coloring', 'Color'), call.color),
    if (on.isNotEmpty) (('Put', 'Putting', 'Put'), on),
  ];
}

/// What [call]'s words say before the chats and after them.
_Phrase _phrase(ChatsCall call) {
  if (call.tool == 'chats_delete') {
    return (('Deleted', 'Deleting', 'Delete'), '');
  }
  if (call.tool == 'chats_archive') {
    return call.back
        ? (('Brought back', 'Bringing back', 'Bring back'), '')
        : (('Archived', 'Archiving', 'Archive'), '');
  }
  final changes = _changes(call);
  return changes.length == 1
      ? changes.single
      : (('Changed', 'Changing', 'Change'), '');
}

String _said((String, String, String) verb, Said said) => switch (said) {
  Said.did => verb.$1,
  Said.doing => verb.$2,
  Said.tried => verb.$3,
};

/// A row's words: what the call did, the one chat it did it to ('' for
/// several, which the first part counts), and what follows the chat:
/// ("Colored", "Price labels", "amber"), ("Archived 11 chats", "", "").
(String, String, String) chatsRow(ChatsCall call, Said said, ChatNames names) {
  if (archivesItself(call, names)) {
    return switch (said) {
      Said.did => ('Archives this chat when the turn ends', '', ''),
      _ => (
        '${_said(_phrase(call).$1, said)} this chat when the turn ends',
        '',
        '',
      ),
    };
  }
  final (verbs, tail) = _phrase(call);
  final verb = _said(verbs, said);
  final chats = chatsOf(call, names);
  if (chats.length == 1) {
    final (id, title) = chats.single;
    return (verb, names.of(id, title), tail);
  }
  final head = '$verb ${chats.isEmpty ? 'chats' : _count(chats.length)}';
  return (tail.isEmpty ? head : '$head $tail', '', '');
}

/// What a permission prompt for [call] asks: the row's words with up to
/// three chats named, everything it changes, and whether it ends what runs
/// there, which a chat's row wouldn't tell before it is allowed. With more
/// chats, all their titles follow, each on its line; when the call doesn't
/// say which chats, a line says that.
String chatsAsk(ChatsCall call, ChatNames names) {
  final chats = chatsOf(call, names);
  final known = [
    for (final (id, _) in chats)
      if (id == names.self || names.titleOf(id) != null) names.of(id),
  ];
  final unknown = chats.length - known.length;
  final all = [
    ...known,
    if (unknown > 0 && known.isNotEmpty) _count(unknown, 'unknown chat'),
  ];
  final many = chats.length > _most;
  final who = call.unnamed
      ? 'chats'
      : many || known.isEmpty && unknown > 1
      ? _count(chats.length)
      : known.isEmpty
      ? 'a chat'
      : all.length == 1
      ? all.single
      : '${all.take(all.length - 1).join(', ')} and ${all.last}';
  final (verbs, tail) = _phrase(call);
  final update = call.tool == 'chats_update';
  final changes = update ? _changes(call) : const <_Phrase>[];
  final line = [
    verbs.$3,
    who,
    if (tail.isNotEmpty) tail,
    if (archivesItself(call, names)) 'when the turn ends',
    if (call.stop && !call.back && !update) 'and end what runs there',
  ].join(' ');
  return [
    if (changes.length > 1)
      '$line: ${changes.map((c) => _listed(c, Said.tried)).join(', ')}'
    else
      line,
    if (call.unnamed) "The agent didn't say which chats.",
    if (many) ...all,
  ].join('\n');
}

/// What stands under the row of a call that answered, each a line of its
/// own: what changed, where the row can't say it, what a delete took and
/// left behind, and the chats left alone.
List<String> chatsNotes(ChatsCall call, ChatNames names) {
  final done = call.done;
  if (done.isEmpty) return const [];
  final deleted = call.tool == 'chats_delete';
  final changes = call.tool == 'chats_update'
      ? _changes(call)
      : const <_Phrase>[];
  final unread = [
    for (final c in done)
      if (c.unread && !c.later) names.of(c.id, c.title),
  ];
  final waits = [
    if (call.tool == 'chats_update')
      for (final c in done)
        if (c.later) names.of(c.id, c.title),
  ];
  final files = done.fold(0, (n, c) => n + c.files);
  final homes = done.where((c) => c.files > 0).length;
  final went = switch ((done.length, homes)) {
    (1, _) => 'its scratch folder went with it',
    (_, 1) => 'a scratch folder went with them',
    _ => 'scratch folders went with them',
  };
  final trees = [for (final c in done) ...c.worktrees];
  final kept = <String, List<String>>{};
  for (final c in done) {
    if (c.note.isNotEmpty) (kept[c.note] ??= []).add(names.of(c.id, c.title));
  }
  final changed = {for (final c in done) c.id};
  String why(Iterable<ChatLeft> left) =>
      _names([for (final l in left) '${names.of(l.id, l.title)} (${l.why})']);
  final part = call.left.where((l) => changed.contains(l.id));
  final alone = call.left.where((l) => !changed.contains(l.id));
  return [
    if (changes.length > 1)
      capital(changes.map((c) => _listed(c, Said.did)).join(', ')),
    if (waits.isNotEmpty && done.length == 1)
      'The model or effort changes when its turn ends'
    else if (waits.isNotEmpty)
      'Model or effort changes when the turn ends: ${_names(waits)}'
    else if (done.any((c) => c.later) && !archivesItself(call, names))
      'Archives this chat when the turn ends',
    if (unread.isNotEmpty)
      switch ((done.length, deleted)) {
        (1, true) => 'Its last answer was not read',
        (1, false) => 'Its last answer is not read yet',
        (_, true) => '${unread.length} not read: ${_names(unread)}',
        (_, false) => '${unread.length} not read yet: ${_names(unread)}',
      },
    if (files > 0) '${_count(files, 'file')} of $went',
    for (final w in trees.take(_most))
      [
        'Worktree ${baseName(w.path)} stays',
        if (w.branch.isNotEmpty) 'on branch ${w.branch}',
        if (w.usedBy.isNotEmpty) 'used by ${_names(w.usedBy)}',
      ].join(', '),
    if (trees.length > _most)
      'And ${_count(trees.length - _most, 'more worktree')}',
    for (final MapEntry(:key, :value) in kept.entries)
      if (done.length == 1) capital(key) else '${_names(value)}: $key',
    if (part.isNotEmpty) 'Only in part: ${why(part)}',
    if (alone.isNotEmpty) 'Left alone: ${why(alone)}',
  ];
}

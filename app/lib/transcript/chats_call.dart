/// A call of one of Nushi's tools that change several chats at once (ADR
/// 0174): `chats_archive`, `chats_delete` and `chats_update`, as its input
/// and its answer read.
library;

import 'dart:convert';

import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/transcript/tool_parts.dart';

/// A chat such a call changed, as its answer says.
class ChatDone {
  new _(Map<String, Object?> j)
    : id = _text(j['id']),
      title = _text(j['title']),
      unread = j['unread'] == true,
      later = j['later'] == true,
      was = switch (j['was']) {
        final Map<String, Object?> was => was.keys.toSet(),
        _ => const {},
      },
      files = switch (j['files']) {
        final int n => n,
        _ => 0,
      },
      note = _text(j['note']),
      worktrees = [
        for (final w in _maps(j['worktrees']))
          (
            path: _text(w['path']),
            branch: _text(w['branch']),
            usedBy: [
              if (w['used_by'] case final List<Object?> titles)
                for (final t in titles) _text(t),
            ],
          ),
      ];

  final String id;
  final String title;

  /// Its last answer hadn't been looked at.
  final bool unread;

  /// It changes as a turn ends: the calling chat, which is archived then, or
  /// one whose new model or effort waits for that.
  final bool later;

  /// The arguments whose values before it gives: those that changed.
  final Set<String> was;

  /// How many files went with a deleted chat's scratch folder.
  final int files;

  /// What else a delete left behind, the daemon's words.
  final String note;

  /// A deleted chat's worktrees, which stay.
  final List<({String path, String branch, List<String> usedBy})> worktrees;
}

/// A chat such a call left alone, and why, the daemon's words with the chat
/// as "it" ("it is working").
typedef ChatLeft = ({String id, String title, String why});

/// One call. [ids] are the chats it names, each once, none for the calling
/// chat; [done] and [left] are its answer's, none while it hasn't come, for
/// a failed call or an answer cut short.
class ChatsCall {
  new _(
    this.tool,
    Map<String, Object?> args,
    Map<String, Object?> answer, {
    required this.known,
  }) : ids = {
         if (args['ids'] case final List<Object?> ids)
           for (final id in ids) _text(id),
       }.toList(),
       back = tool == 'chats_archive' && args['archived'] == false,
       stop = args['stop'] == true,
       pinned = switch (args['pinned']) {
         final bool on => on,
         _ => null,
       },
       color = _text(args['color']),
       model = _text(args['model']),
       effort = _text(args['effort']),
       done = [
         for (final j in _maps(answer['changed'] ?? answer['deleted']))
           ChatDone._(j),
       ],
       left = [
         for (final j in _maps(answer['left']))
           (id: _text(j['id']), title: _text(j['title']), why: _text(j['why'])),
       ];

  final String tool;
  final List<String> ids;

  /// Whether its arguments came whole. Without them no [ids] doesn't mean
  /// the calling chat.
  final bool known;

  /// Whether it can't be said which chats it is for, before it answers. A
  /// delete never means the calling chat.
  bool get unnamed =>
      done.isEmpty && ids.isEmpty && (!known || tool == 'chats_delete');

  /// Whether it brings archived chats back.
  final bool back;
  final bool stop;
  final bool? pinned;
  final String color;
  final String model;
  final String effort;
  final List<ChatDone> done;
  final List<ChatLeft> left;

  static const tools = {'chats_archive', 'chats_delete', 'chats_update'};

  /// [it] read as one; null for any other call.
  static ChatsCall? of(Item it) =>
      it.mcpServer != nushiServer || !tools.contains(it.mcpTool)
      ? null
      : _read[it] ??= ChatsCall._(
          it.mcpTool,
          toolArguments(it),
          // A failed call's text is the refusal, and a prompt's isn't an
          // answer.
          it.status != 'completed' || it.kind == ItemKind.ITEM_KIND_PERMISSION
              ? const {}
              : _object(serverOutput(it.text)),
          known: knownArguments(it) != null,
        );
}

/// Each call read once: an update makes a new item.
final _read = Expando<ChatsCall>();

Map<String, Object?> _object(String text) {
  if (!text.trimLeft().startsWith('{')) return const {};
  try {
    return switch (jsonDecode(text)) {
      final Map<String, Object?> j => j,
      _ => const {},
    };
  } on FormatException {
    return const {};
  }
}

List<Map<String, Object?>> _maps(Object? list) =>
    list is List<Object?> ? [...list.whereType()] : const [];

/// A string of the agent's or the daemon's, what could make it read as
/// something else marked; '' for anything else.
String _text(Object? value) => value is String ? plainPath(value) : '';

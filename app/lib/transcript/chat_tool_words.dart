/// The words of the rows and permission cards of Nushi's chat tools (ADR
/// 0170).
library;

import 'dart:convert';

import 'package:nushi/chats/chat.dart';
import 'package:nushi/chats/go_to_chat.dart';
import 'package:nushi/controls/folder_button.dart' show folderParts;
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/transcript/chats_call.dart';
import 'package:nushi/transcript/chats_words.dart';
import 'package:nushi/transcript/tool_parts.dart';

/// What the rows of Nushi's chat tools for one chat say, by tool: done,
/// doing, and asked to do or failed, as [serverVerbs] do for the dev
/// servers. Those for several have theirs in chats_words.dart.
const chatVerbs = {
  'chat_send': ('Messaged', 'Messaging', 'Message'),
  'chat_new': ('Started a chat in', 'Starting a chat in', 'Start a chat in'),
  'chat_rename': ('Renamed', 'Renaming', 'Rename'),
};

/// The words of [it], a call of a tool that changes several chats, as one
/// of [chatVerbs] by its status.
Said _saidOf(Item it) => switch (it.status) {
  'failed' => Said.tried,
  'pending' || 'in_progress' => Said.doing,
  _ => Said.did,
};

/// Which of Nushi's chat tools [it] calls ('chat_send'); null for any
/// other call.
String? chatTool(Item it) =>
    it.mcpServer == nushiServer &&
        (chatVerbs.containsKey(it.mcpTool) ||
            ChatsCall.tools.contains(it.mcpTool))
    ? it.mcpTool
    : null;

/// What the app knows that a chat tool's row names: a chat's live title
/// and how to open it ([daemon]), and of the chat whose transcript it's
/// in, its id ([chatId]), a side chat's own for one, and its folder
/// ([home]), where a `chat_new` with no `project` starts one.
class ChatToolLinks {
  const new(this.daemon, {this.chatId = '', this.home = ''});

  final Daemon daemon;
  final String chatId;
  final String home;

  /// The chat a `chat_rename` with no `id` renames: the one the transcript
  /// is of, or for a side chat's the chat it's beside, as a side session's
  /// calls are its chat's.
  ChatState? get own =>
      daemon.chatOf(chatId) ??
      daemon.everyChat.where((c) => c.side.value?.id == chatId).firstOrNull;
}

/// What names the chats of a call for several, by [links].
ChatNames chatNames(ChatToolLinks? links) => links == null
    ? ChatNames((_) => null)
    : ChatNames(
        (id) =>
            links.daemon.chatOf(id) == null && !links.daemon.isAssistantChat(id)
            ? null
            : plainPath(chatTitleOf(links.daemon, id)),
        self: links.chatId,
        own: links.own?.id ?? links.chatId,
      );

/// A field of a chat tool's result, the JSON the daemon answers with
/// (`{"status":"sent","title":…}`, `{"id":…,"project":…}`); null while
/// it hasn't come, for a refusal's text, or one cut short.
String? _result(Item it, String key) {
  if (it.status == 'failed') return null;
  final text = serverOutput(it.text).trim();
  if (!text.startsWith('{')) return null;
  try {
    final out = jsonDecode(text);
    final value = out is Map ? out[key] : null;
    return value is String && value.isNotEmpty ? plainPath(value) : null;
  } on FormatException {
    return null;
  }
}

/// The chat a chat tool's call reached: `chat_send`'s `id`, the chat
/// `chat_new` started or `chat_rename` renamed once its result says it;
/// null before that.
String? chatToolTarget(Item it, {ChatToolLinks? links}) =>
    switch (chatTool(it)) {
      _ when links != null && ChatsCall.of(it) != null => _oneChat(
        ChatsCall.of(it)!,
        it,
        links,
      ),
      'chat_send' => toolArgument(it, 'id'),
      'chat_new' || 'chat_rename' => _result(it, 'id'),
      _ => null,
    };

/// The one chat a call for several ([ChatsCall]) names or changed, for its
/// row's link; null for more than one, for the chat the row is in, and for
/// one it deleted.
String? _oneChat(ChatsCall call, Item it, ChatToolLinks links) {
  if (call.tool == 'chats_delete' && it.status == 'completed') return null;
  final names = chatNames(links);
  final chats = chatsOf(call, names);
  final id = chats.length == 1 ? chats.single.$1 : '';
  return id.isEmpty || id == names.self ? null : id;
}

/// The project a `chat_new` starts its chat in, by its folder's name: its
/// `project`, else the folder its result says, else [home]'s; null when
/// none is known. For a prompt ([ask]) the result isn't read, and a
/// `project` it names is given as its whole path.
String? chatToolProject(Item it, {String home = '', bool ask = false}) {
  final folder =
      toolArgument(it, 'project') ??
      (ask ? null : _result(it, 'project')) ??
      (home.isEmpty ? null : home);
  if (folder == null) return null;
  // A prompt shows the folder the call names whole: two projects may
  // share a name.
  final named = toolArgument(it, 'project');
  return ask && named != null ? plainPath(named) : folderParts(folder).$1;
}

/// A chat tool's row's words, in two parts: what it did (by its status)
/// and the title of the chat it reached, '' when none is named yet.
/// `chat_new` names its project in the first ("Started a chat in
/// bakery-site:"); its title is the call's until there is a chat, as while
/// it runs or once it failed. [ask], the words of a permission prompt for
/// it ("Message Price labels"). `chat_rename` has the chat's old title in
/// the first and its new one in the second ("Renamed Price labels to",
/// "Rye labels").
(String, String) chatToolWords(
  Item it, {
  ChatToolLinks? links,
  bool ask = false,
}) {
  if (ChatsCall.of(it) case final call?) {
    final (head, title, _) = chatsRow(call, _saidOf(it), chatNames(links));
    return (head, title);
  }
  final tool = chatTool(it)!;
  final (did, doing, tried) = chatVerbs[tool]!;
  final verb = switch (it.status) {
    _ when ask => tried,
    'failed' => tried,
    'pending' || 'in_progress' => doing,
    _ => did,
  };
  if (tool == 'chat_rename') {
    final to = toolArgument(it, 'title') ?? '';
    final old = (ask ? null : _result(it, 'old')) ?? _renaming(it, links, to);
    return to.isEmpty ? ('$verb $old', '') : ('$verb $old to', to);
  }
  // A prompt's words come from the call alone: nothing has answered yet,
  // so no text of its item is read as a result.
  final target = ask ? toolArgument(it, 'id') : chatToolTarget(it);
  final fallback =
      (ask ? null : _result(it, 'title')) ??
      (tool == 'chat_new' ? toolArgument(it, 'title') : null) ??
      '';
  final known =
      links != null &&
      target != null &&
      (links.daemon.chatOf(target) != null ||
          links.daemon.isAssistantChat(target));
  final title = target == null
      ? fallback
      : known
      ? chatTitleOf(links.daemon, target, fallback: fallback)
      : (fallback.isEmpty ? 'a chat' : fallback);
  if (tool == 'chat_send') return (verb, title.isEmpty ? 'a chat' : title);
  final project = chatToolProject(it, home: links?.home ?? '', ask: ask);
  final head = project == null
      ? verb.replaceFirst(RegExp(r' in$'), '')
      : '$verb $project';
  return (title.isEmpty ? head : '$head:', title);
}

/// What a chat tool's row says after the chat's title: the color or the
/// model `chats_update` gave it ("Put Price labels" "on opus"); '' for
/// the others.
String chatToolTail(Item it) => switch (ChatsCall.of(it)) {
  final call? => chatsRow(call, _saidOf(it), chatNames(null)).$3,
  null => '',
};

/// The chat a `chat_rename` that hasn't answered is for, by its title now;
/// "a chat" or "this chat" when the app has none, or it's already [to].
String _renaming(Item it, ChatToolLinks? links, String to) {
  final id = toolArgument(it, 'id');
  final chat = id == null ? links?.own : links?.daemon.chatOf(id);
  final now = chat?.title ?? '';
  if (now.isNotEmpty && now != to) return now;
  return id == null ? 'this chat' : 'a chat';
}

/// The model and effort a `chat_new` asks for, "on opus at high effort";
/// null when it names neither, or for any other call.
String? chatToolPicks(Item it) {
  if (chatTool(it) != 'chat_new') return null;
  final model = toolArgument(it, 'model');
  final effort = toolArgument(it, 'effort');
  if (model == null && effort == null) return null;
  return [
    if (model != null) 'on $model',
    if (effort != null) 'at $effort effort',
  ].join(' ');
}

/// A chat tool's row's words as one line, a new chat's model and effort
/// before its title: for its run's line, a find and a permission prompt
/// ([ask]), which for many chats has a line for each.
String chatToolLine(Item it, {ChatToolLinks? links, bool ask = false}) {
  if (ChatsCall.of(it) case final call?) {
    final names = chatNames(links);
    if (ask) {
      // Answered, the card has one line.
      final whole = chatsAsk(call, names);
      return it.status == 'pending' ? whole : whole.split('\n').first;
    }
    final (head, title, tail) = chatsRow(call, _saidOf(it), names);
    return [
      head,
      if (title.isNotEmpty) title,
      if (tail.isNotEmpty) tail,
    ].join(' ');
  }
  final (head, title) = chatToolWords(it, links: links, ask: ask);
  final picks = chatToolPicks(it);
  if (title.isEmpty) return picks == null ? head : '$head $picks';
  return picks == null
      ? '$head $title'
      : '${head.substring(0, head.length - 1)} $picks: $title';
}

/// Whether [it] is a chat tool's call that failed and says why.
bool chatToolRefused(Item it) =>
    chatTool(it) != null && it.status == 'failed' && it.text.trim().isNotEmpty;

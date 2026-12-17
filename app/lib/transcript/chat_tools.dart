/// The rows of Nushi's chat tools (ADR 0170): `chat_send` and `chat_new`,
/// named for what they did, the chat they reached a link to it.
library;

import 'dart:convert';
import 'dart:math' show max;

import 'package:nushi/chats/go_to_chat.dart';
import 'package:nushi/controls/controls.dart';
import 'package:nushi/controls/folder_button.dart' show folderParts;
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/theme/theme.dart';
import 'package:nushi/transcript/from_chat_label.dart' show oneLine;
import 'package:nushi/transcript/tool_parts.dart';
import 'package:nushi/transcript/typed.dart';

/// What the rows of Nushi's chat tools say, by tool: done, doing, and
/// asked to do or failed, as [serverVerbs] do for the dev servers.
const chatVerbs = {
  'chat_send': ('Messaged', 'Messaging', 'Message'),
  'chat_new': ('Started a chat in', 'Starting a chat in', 'Start a chat in'),
};

/// Which of Nushi's chat tools [it] calls ('chat_send'); null for any
/// other call.
String? chatTool(Item it) =>
    it.mcpServer == nushiServer && chatVerbs.containsKey(it.mcpTool)
    ? it.mcpTool
    : null;

/// What the app knows that a chat tool's row names: a chat's live title
/// and how to open it ([daemon]), and the folder of the chat whose
/// transcript it's in ([home]), where a `chat_new` with no `project`
/// starts one.
class ChatToolLinks {
  const new(this.daemon, {this.home = ''});

  final Daemon daemon;
  final String home;
}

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
/// `chat_new` started once its result says it; null before that.
String? chatToolTarget(Item it) => switch (chatTool(it)) {
  'chat_send' => toolArgument(it, 'id'),
  'chat_new' => _result(it, 'id'),
  _ => null,
};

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
/// bakery-site:"), and none while it runs or once it failed. [ask], the
/// words of a permission prompt for it ("Message Price labels").
(String, String) chatToolWords(
  Item it, {
  ChatToolLinks? links,
  bool ask = false,
}) {
  final tool = chatTool(it)!;
  final (did, doing, tried) = chatVerbs[tool]!;
  final verb = switch (it.status) {
    _ when ask => tried,
    'failed' => tried,
    'pending' || 'in_progress' => doing,
    _ => did,
  };
  // A prompt's words come from the call alone: nothing has answered yet,
  // so no text of its item is read as a result.
  final target = ask ? toolArgument(it, 'id') : chatToolTarget(it);
  final fallback = ask ? '' : _result(it, 'title') ?? '';
  final known =
      links != null &&
      target != null &&
      (links.daemon.chatOf(target) != null ||
          links.daemon.isAssistantChat(target));
  final title = target == null
      ? ''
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

/// A chat tool's row's words as one line: for its run's line, a find
/// and a permission prompt ([ask]).
String chatToolLine(Item it, {ChatToolLinks? links, bool ask = false}) {
  final (head, title) = chatToolWords(it, links: links, ask: ask);
  return title.isEmpty ? head : '$head $title';
}

/// A chat tool's row's title: what it did, then the chat's title as a
/// link to it where the app has that chat ([links]); typed out as it
/// comes and shining while it runs, as any row's title.
class ChatToolTitle extends StatelessWidget {
  const new(this.item, {required this.shine, super.key, this.links});

  final Item item;
  final ChatToolLinks? links;
  final bool shine;

  @override
  Widget build(BuildContext context) => switch ((links, chatToolTarget(item))) {
    (final links?, final target?) => ChatWatch(
      links.daemon,
      target,
      builder: _build,
    ),
    _ => _build(context),
  };

  Widget _build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final style = theme.ui(theme.t.textSecondary);
    final (head, title) = chatToolWords(item, links: links);
    final target = chatToolTarget(item);
    final known = links;
    if (known == null ||
        target == null ||
        title.isEmpty ||
        known.daemon.chatOf(target) == null &&
            !known.daemon.isAssistantChat(target)) {
      final line = title.isEmpty ? head : '$head $title';
      return Typed(
        TextSpan(text: line, style: style),
        shine: shine,
      );
    }
    // One line. Narrow, the link takes the room the head leaves, but
    // never less than half of it: the head, which says where the chat
    // went, gives way only past that, each to an ellipsis.
    return LayoutBuilder(
      builder: (context, box) {
        final room = box.maxWidth;
        var most = double.infinity;
        if (room.isFinite) {
          final words = TextPainter(
            text: TextSpan(text: head, style: style),
            textDirection: TextDirection.ltr,
            textScaler: MediaQuery.textScalerOf(context),
            maxLines: 1,
          )..layout();
          most = max(room / 2, room - words.width - 4);
          words.dispose();
        }
        return Row(
          mainAxisSize: MainAxisSize.min,
          spacing: 4,
          children: [
            Flexible(
              child: Typed(
                TextSpan(text: head, style: style),
                shine: shine,
              ),
            ),
            ConstrainedBox(
              constraints: BoxConstraints(maxWidth: most),
              child: oneLine(
                LinkText(
                  title,
                  tooltip: 'Open $title',
                  onTap: () => goToChat(context, known.daemon, target),
                ),
              ),
            ),
          ],
        );
      },
    );
  }
}

/// A failed chat tool's refusal, under its row: the daemon's fixed words
/// ("That chat is archived. Use chat_new for a new one."), so why it
/// failed shows without opening it.
class ChatToolRefusal extends StatelessWidget {
  const new(this.item, {required this.indent, super.key});

  final Item item;

  /// Where its row's title starts.
  final double indent;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    return Padding(
      padding: EdgeInsets.fromLTRB(indent, 0, 12, 6),
      child: Text(
        serverOutput(item.text).trim(),
        maxLines: 3,
        overflow: TextOverflow.ellipsis,
        style: theme.ui(theme.t.textMuted, size: 12),
      ),
    );
  }
}

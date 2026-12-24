import 'dart:async';

import 'package:nushi/agents/agents.dart';
import 'package:nushi/chats/chat.dart';
import 'package:nushi/controls/menu.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';

/// Whether the chat can be rewound to [item] as the daemon says: to just
/// before a user message, never one another chat's agent sent (ADR 0170),
/// which isn't the user's to edit. To just after a step of the agent's
/// ([rewindsInPlace]), once something came after it; and, for the line of a
/// rewind, to before that rewind, until the chat goes on.
bool canRewindTo(ChatState chat, Item item) =>
    chat.canRewind &&
    !chat.busy &&
    !chat.archived &&
    item.rewindable &&
    !item.hasFromChat() &&
    switch (item.kind) {
      ItemKind.ITEM_KIND_USER_MESSAGE => true,
      ItemKind.ITEM_KIND_NOTICE => !_followed(chat, item, _isTalk),
      ItemKind.ITEM_KIND_TOOL_CALL => _followed(
        chat,
        item,
        (it) => _isTalk(it) || it.kind == ItemKind.ITEM_KIND_TOOL_CALL,
      ),
      _ => _followed(chat, item, _isTalk),
    };

/// Whether [it] is something that was said, or the summary that stands for
/// it. The calls after a message of the agent's are of the same step.
bool _isTalk(Item it) => switch (it.kind) {
  ItemKind.ITEM_KIND_USER_MESSAGE ||
  ItemKind.ITEM_KIND_AGENT_MESSAGE ||
  ItemKind.ITEM_KIND_THOUGHT => true,
  ItemKind.ITEM_KIND_NOTICE => it.status == 'summary',
  _ => false,
};

/// Whether anything that [counts] comes after [item].
bool _followed(ChatState chat, Item item, bool Function(Item) counts) {
  for (final it in chat.items.reversed) {
    if (it.id == item.id) return false;
    if (counts(it)) return true;
  }
  return false;
}

/// Whether [chat]'s agent goes back within its session, with a way back
/// (`Agent.rewinds_in_place`, deshi).
bool rewindsInPlace(ChatState chat) =>
    knownAgents[chat.agent]?.rewindsInPlace ?? false;

/// The longest the composer stays locked: past the minute the daemon gives
/// a rewind. A Stop that takes a message back has no limit of its own (an
/// agent can ignore the cancel), and a wedged agent mustn't take the box
/// with it; a message that comes after this goes after what was typed.
const rewindLockLimit = Duration(seconds: 90);

/// Runs [wait], for a message coming back to the box, with [chat]'s
/// composer locked ([ChatState.rewinding]); however it ends, the box opens.
Future<void> whileRewinding(
  ChatState chat,
  Future<void> Function() wait,
) async {
  chat.rewinding.value = true;
  final limit = Timer(rewindLockLimit, () => chat.rewinding.value = false);
  try {
    await wait();
  } finally {
    limit.cancel();
    chat.rewinding.value = false;
  }
}

/// Whether a Stop may take [chat]'s last message back: the agent hasn't
/// answered it with text or a tool call of its own, as the daemon's Stop
/// reads it (lastUnanswered). A subagent's steps after a message that began
/// its own turn aren't an answer: a background one goes on working past the
/// turn that started it. After a steered message they are the running
/// turn's work, as its own steps are. A schedule's message is never taken
/// back: it isn't the user's to edit, nor is another chat's (ADR 0170).
/// Both sides' tests read internal/features/chats/testdata/unanswered.json.
bool unanswered(ChatState chat) {
  final items = chat.items;
  var i = items.length - 1;
  while (i >= 0 && items[i].kind != ItemKind.ITEM_KIND_USER_MESSAGE) {
    i--;
  }
  if (i < 0 || items[i].scheduled.isNotEmpty || items[i].hasFromChat()) {
    return false;
  }
  final steered = items[i].steered;
  return !items
      .skip(i + 1)
      .any(
        (it) =>
            (it.parent.isEmpty || steered) &&
            (it.kind == ItemKind.ITEM_KIND_AGENT_MESSAGE ||
                it.kind == ItemKind.ITEM_KIND_TOOL_CALL),
      );
}

/// Asks, then cuts the chat back to just before [item] and puts the message
/// in the composer to edit. A chat that can go forward again
/// ([rewindsInPlace]) isn't asked about.
Future<void> rewind(
  BuildContext context,
  Daemon daemon,
  ChatState chat,
  Item item,
) async {
  if (rewindsInPlace(chat)) return await rewindTo(context, daemon, chat, item);
  if (!await confirm(
        context,
        'Rewind to here?',
        '${chat.agentName} forgets everything from this message on; the '
            'message goes back in the box.\n\nFiles aren’t rewound: '
            '${chat.agentName}’s changes since then stay.',
        'Rewind',
      ) ||
      !context.mounted) {
    return;
  }
  await rewindTo(context, daemon, chat, item);
}

/// Cuts the chat back to [item] ([canRewindTo]), without asking, and puts a
/// message in the composer to edit. One at a time: the box stays locked
/// for the first. Undoing a rewind takes the message out of the box again,
/// if the box holds just that, as it came.
Future<void> rewindTo(
  BuildContext context,
  Daemon daemon,
  ChatState chat,
  Item item,
) async {
  if (chat.rewinding.value) return;
  await tryOrShow(
    context,
    () => whileRewinding(chat, () async {
      final r = await daemon.client.rewindChat(
        RewindChatRequest(chatId: chat.id, itemId: item.id),
      );
      if (r.hasMessage()) {
        chat.takeBack.value = r.message;
        return;
      }
      final back = chat.broughtBack;
      chat.broughtBack = null; // no later rewind's to undo
      if (item.status == 'rewound' && back != null && chat.draft.holds(back)) {
        chat.draft.take();
      }
    }),
  );
}

/// A user message with "Rewind to here" in its context menu, when
/// [onRewind] is set; its hover row has it too, and Esc Esc in the box
/// lists them all (`rewind_picker.dart`).
class RewindTarget extends StatelessWidget {
  const new({required this.child, super.key, this.onRewind});

  final Widget child;
  final VoidCallback? onRewind;

  @override
  Widget build(BuildContext context) {
    final run = onRewind;
    if (run == null) return child;
    return Menu(
      entries: [
        MenuEntry('Rewind to here', onPick: run, running: 'Rewinding…'),
      ],
      builder: (context, open) => GestureDetector(
        onSecondaryTapUp: (d) => open(d.localPosition),
        child: child,
      ),
    );
  }
}

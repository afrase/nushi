part of 'daemon.dart';

/// Side chats: forks of a chat, opened beside it, not in the chats' list.
extension DaemonSides on Daemon {
  /// Opens [chat]'s side chat (a fork of it, ForkChat; one at a time),
  /// unless it has one; one on its way is waited for.
  Future<void> openSide(ChatState chat) async {
    if (chat.side.value != null) return;
    try {
      await (chat.sideOpening ??= _fork(chat));
    } finally {
      chat.sideOpening = null;
    }
  }

  Future<void> _fork(ChatState chat) async {
    chat.forking.value = true;
    try {
      final resp = await client.forkChat(ForkChatRequest(chatId: chat.id));
      _showSide(chat, resp.chatId);
    } finally {
      chat.forking.value = false;
    }
  }

  /// Ends [chat]'s side chat, if it has one: out of the app at once, done
  /// once the daemon has closed it too.
  Future<void> closeSide(ChatState chat) async {
    final side = chat.side.value;
    if (side == null) return;
    chat.side.value = null;
    await client.closeSideChat(CloseSideChatRequest(chatId: side.id));
  }

  /// Ends [chat]'s side chat as its × does (ArchiveSideChat, ADR 0115):
  /// the daemon archives one with messages, and this returns the archived
  /// chat's id; '' when it kept nothing (it was empty, or already gone).
  Future<String> archiveSide(ChatState chat) async {
    final side = chat.side.value;
    if (side == null) return '';
    final r = await client.archiveSideChat(
      ArchiveSideChatRequest(chatId: side.id),
    );
    if (chat.side.value == side) chat.side.value = null;
    _changed();
    return r.chatId;
  }

  /// Undoes [archiveSide] (RestoreSideChat): the archived chat [archived]
  /// is [chat]'s side chat again, shown beside it, what was written in
  /// [was]'s box in its own.
  Future<void> restoreSide(
    ChatState chat,
    String archived, {
    ChatState? was,
  }) async {
    final r = await client.restoreSideChat(
      RestoreSideChatRequest(chatId: archived),
    );
    _showSide(
      chat,
      r.chatId,
      was: was,
      todo: was?.todo ?? '',
      title: was?.title ?? '',
    );
    _changed();
  }

  /// Puts the focus chat [id] beside the assistant's [chat]
  /// (OpenTodoFocus's answer): the one there already, or loaded now;
  /// [todo] and [title] its item's note and its title until its snapshot
  /// says; [picked] says it picks up from its item's notes. The keyboard
  /// goes in its box; its pane is raised by the caller (showSide).
  void showFocus(
    ChatState chat,
    String id, {
    String todo = '',
    String title = '',
    bool picked = false,
  }) {
    if (chat.side.value?.id != id) {
      _showSide(chat, id, todo: todo, title: title);
    }
    final side = chat.side.value;
    if (side == null) return;
    chat.sideHidden.value = false;
    if (picked) side.picked = true;
    side.draft.askFocus();
    _changed();
  }

  /// Shows the side chat [id] beside [chat], loading it, with what was
  /// written in [was]'s box in its own. [todo] and [title] are a focus
  /// chat's, there before it shows: its header and what's kept of its box
  /// (`Drafts`) go by its item before its snapshot comes.
  void _showSide(
    ChatState chat,
    String id, {
    ChatState? was,
    String todo = '',
    String title = '',
  }) {
    final side = ChatState(id, chat.folder)
      ..agent = chat.agent
      ..todo = todo
      ..title = title;
    if (was != null) side.draft.takeFrom(was.draft);
    unawaited(_load(side));
    chat.sideHidden.value = false;
    chat.side.value = side;
    _sideShown(chat, id);
  }

  /// Applies [e] to [side]; a turn that ends while it's hidden is unseen
  /// (its chip's dot) until it shows again.
  void _applySide(ChatState side, EventsResponse e) {
    final was = side.busy;
    side.apply(e);
    if (was &&
        !side.busy &&
        everyChat.any((c) => c.side.value == side && c.sideHidden.value)) {
      side.done = true;
    }
  }

  /// A side chat the daemon ended (its chat reloaded, moved or archived,
  /// or its agent quit).
  void _sideGone(ChatState side) {
    for (final chat in everyChat) {
      if (chat.side.value == side) chat.side.value = null;
    }
    _changed();
  }
}

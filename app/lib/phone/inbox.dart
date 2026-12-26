import 'package:flutter/foundation.dart';
import 'package:nushi/agents/agents.dart';
import 'package:nushi/chats/chat.dart';
import 'package:nushi/controls/folder_button.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/sidebar/sidebar_groups.dart' show twinParents;
import 'package:nushi/sidebar/sidebar_view.dart' show pinnedChats;

/// The two views of the chats that don't need the user.
enum InboxTab { recent, pinned }

/// What the phone's list of chats holds, each chat in one place of a view:
/// the assistant's while it's on, those that need the user, and the rest
/// as Recent or Pinned. Archived chats and side chats are in none.
@immutable
class Inbox {
  const new _({
    required this.assistant,
    required this.needs,
    required this.recent,
    required this.pinned,
    required this.twins,
  });

  factory of(Daemon daemon) {
    final live = [
      for (final c in daemon.chats.values)
        if (!c.archived) c,
    ]..sort(_newest);
    return ._(
      assistant: assistantOf(daemon),
      needs: [
        for (final c in live)
          if (c.needsYou) c,
      ],
      recent: [
        for (final c in live)
          if (!c.needsYou) c,
      ],
      pinned: [
        for (final c in pinnedChats(daemon))
          if (!c.needsYou) c,
      ],
      twins: twinParents({
        for (final c in live)
          if (!c.scratch) c.home,
      }),
    );
  }

  /// [daemon]'s assistant's chat while the assistant says it's on; never
  /// once it's off.
  static ChatState? assistantOf(Daemon daemon) =>
      (daemon.assistant.value?.on ?? false) ? daemon.assistantChat : null;

  final ChatState? assistant;

  /// Those that need the user, the last touched first.
  final List<ChatState> needs;

  /// All the others, pinned ones too, the last touched first.
  final List<ChatState> recent;

  /// The pinned ones of [recent], in the order the daemon keeps.
  final List<ChatState> pinned;

  /// For projects that share a name, what tells them apart ([twinParents]).
  final Map<String, String> twins;

  List<ChatState> rest(InboxTab tab) => switch (tab) {
    .recent => recent,
    .pinned => pinned,
  };

  bool get isEmpty => assistant == null && needs.isEmpty && recent.isEmpty;

  /// Its chats that match [query], each word of it in what [_words] says
  /// of the chat, in the same order; itself for an empty one.
  Inbox matching(String query) {
    final terms = query.toLowerCase().split(RegExp(r'\s+'))
      ..removeWhere((w) => w.isEmpty);
    if (terms.isEmpty) return this;
    List<ChatState> those(List<ChatState> chats) => [
      for (final c in chats)
        if (_hasAll(_words(c), terms)) c,
    ];
    return ._(
      assistant: switch (assistant) {
        final a? when _hasAll(['Assistant', agentTitle(a.agent)], terms) => a,
        _ => null,
      },
      needs: those(needs),
      recent: those(recent),
      pinned: those(pinned),
      twins: twins,
    );
  }

  /// What a chat's row says before its project's name ('' for nothing):
  /// what tells it from another of that name, as the path it is.
  String before(ChatState c) => switch (c.scratch ? null : twins[c.home]) {
    null || '' => '',
    final twin => twin.endsWith('/') ? twin : '$twin/',
  };

  /// The last touched first; those touched at once, as they came, so two
  /// never trade places between builds.
  static int _newest(ChatState a, ChatState b) {
    if (b.updated.compareTo(a.updated) case final n when n != 0) return n;
    if (b.created.compareTo(a.created) case final n when n != 0) return n;
    return a.id.compareTo(b.id);
  }

  /// What a search finds [c] by: its title, its agent, and its project as
  /// its row says it ("work/seeds") and by its path, whole or from "~".
  List<String> _words(ChatState c) => [
    c.shownTitle,
    agentTitle(c.agent),
    '${before(c)}${folderParts(c.home, scratch: c.scratch).$1}',
    if (!c.scratch) ...[c.home, tildePath(c.home)],
  ];

  static bool _hasAll(List<String> texts, List<String> terms) {
    final lower = [for (final s in texts) s.toLowerCase()];
    return terms.every((w) => lower.any((s) => s.contains(w)));
  }

  @override
  bool operator ==(Object other) =>
      other is Inbox &&
      other.assistant == assistant &&
      listEquals(other.needs, needs) &&
      listEquals(other.recent, recent) &&
      listEquals(other.pinned, pinned) &&
      mapEquals(other.twins, twins);

  @override
  int get hashCode => Object.hash(
    assistant,
    Object.hashAll(needs),
    Object.hashAll(recent),
    Object.hashAll(pinned),
  );
}

/// Why a chat needs the user, in the list's words: never the agent's,
/// which are in the chat, on the prompt itself.
enum NeedsWhy {
  answer('Waiting for your answer'),
  checks('Pull request checks failed');

  new(this.words);

  final String words;

  /// Why [chat] does now; null while it doesn't.
  static NeedsWhy? of(ChatState chat) => !chat.needsYou
      ? null
      : chat.waiting
      ? answer
      : checks;
}

/// Builds with [daemon]'s [Inbox], all of it and what of it matches
/// [query]: again when the daemon tells of a change, or a chat changes in
/// a way that moves it in the lists or finds it. The lists are sorted then
/// alone, once for all that changed since the last build (the list after
/// a reconnect changes many chats at once): not for the rest of what a
/// chat's look tells (a row follows its own chat), nor at each letter
/// typed. An agent's name finds its chats, so a search is made again as
/// the names come ([agentList]) too.
class InboxBuilder extends StatefulWidget {
  const new({
    required this.daemon,
    required this.query,
    required this.builder,
    super.key,
  });

  final Daemon daemon;
  final String query;
  final Widget Function(BuildContext context, Inbox inbox) builder;

  @override
  State<InboxBuilder> createState() => _InboxBuilderState();
}

class _InboxBuilderState extends State<InboxBuilder> {
  /// The chats followed, the assistant's too, each with what its place
  /// came from ([_place]) and how to stop.
  final _chats = <ChatState, ({Object place, VoidCallback listener})>{};
  ChatState? _assistant;

  /// The lists, and what of them matches; null when what they came from
  /// changed since, to be made again by the next build.
  Inbox? _all;
  Inbox? _shown;

  /// What puts a chat where it is in the lists, and what finds it; of the
  /// assistant's, which has a place of its own, what finds it.
  Object _place(ChatState c) => c == _assistant
      ? c.agent
      : (
          c.archived,
          c.needsYou,
          c.pin,
          c.updated,
          c.created,
          c.shownTitle,
          c.agent,
          c.home,
          c.scratch,
        );

  @override
  void initState() {
    super.initState();
    widget.daemon.addListener(_told);
    agentList.addListener(_named);
    _follow();
  }

  @override
  void didUpdateWidget(InboxBuilder old) {
    super.didUpdateWidget(old);
    if (old.daemon != widget.daemon) {
      old.daemon.removeListener(_told);
      widget.daemon.addListener(_told);
      _follow();
      _all = _shown = null;
    } else if (old.query != widget.query) {
      _shown = null;
    }
  }

  @override
  void dispose() {
    widget.daemon.removeListener(_told);
    agentList.removeListener(_named);
    for (final MapEntry(key: c, value: v) in _chats.entries) {
      c.look.removeListener(v.listener);
    }
    super.dispose();
  }

  /// The daemon's list changed, or the link did, which the screen shows.
  void _told() => setState(_follow);

  /// The agents were listed, maybe under other names, which a search finds
  /// chats by.
  void _named() {
    if (widget.query.isNotEmpty) setState(() => _shown = null);
  }

  /// Follows the chats there are now; other ones than it did are sorted
  /// anew.
  void _follow() {
    final assistant = Inbox.assistantOf(widget.daemon);
    final now = {...widget.daemon.chats.values, ?assistant};
    if (assistant != _assistant) _all = null;
    _assistant = assistant;
    for (final c in _chats.keys.toSet().difference(now)) {
      c.look.removeListener(_chats.remove(c)!.listener);
      _all = null;
    }
    for (final c in now) {
      if (_chats.containsKey(c)) continue;
      void listener() => _moved(c);
      c.look.addListener(listener);
      _chats[c] = (place: _place(c), listener: listener);
      _all = null;
    }
  }

  void _moved(ChatState c) {
    final (:place, :listener) = _chats[c]!;
    final now = _place(c);
    if (now == place) return;
    _chats[c] = (place: now, listener: listener);
    setState(() => c == _assistant ? _shown = null : _all = null);
  }

  @override
  Widget build(BuildContext context) {
    var all = _all;
    if (all == null) {
      all = _all = .of(widget.daemon);
      _shown = null;
    }
    return widget.builder(context, _shown ??= all.matching(widget.query));
  }
}

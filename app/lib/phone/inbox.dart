import 'package:flutter/foundation.dart';
import 'package:nushi/agents/agents.dart';
import 'package:nushi/chats/chat.dart';
import 'package:nushi/controls/folder_button.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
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

  /// [daemon]'s chats that match [query] ([_matches]).
  factory of(Daemon daemon, {String query = ''}) {
    final terms = query.toLowerCase().split(RegExp(r'\s+'))
      ..removeWhere((w) => w.isEmpty);
    // Its chat while the assistant says it's on; never once it's off.
    final assistant = (daemon.assistant.value?.on ?? false)
        ? daemon.assistantChat
        : null;
    final live = [
      for (final c in daemon.chats.values)
        if (!c.archived) c,
    ];
    final shown = [
      for (final c in live)
        if (_matches(c, terms)) c,
    ]..sort(_newest);
    return ._(
      assistant:
          assistant != null &&
              _hasAll(['Assistant', agentTitle(assistant.agent)], terms)
          ? assistant
          : null,
      needs: [
        for (final c in shown)
          if (c.needsYou) c,
      ],
      recent: [
        for (final c in shown)
          if (!c.needsYou) c,
      ],
      pinned: [
        for (final c in pinnedChats(daemon))
          if (!c.needsYou && _matches(c, terms)) c,
      ],
      // Of every chat, not those that match: a name stays the same as the
      // user types.
      twins: twinParents({
        for (final c in live)
          if (!c.scratch) c.home,
      }),
    );
  }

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

  /// The last touched first; those touched at once, as they came, so two
  /// never trade places between builds.
  static int _newest(ChatState a, ChatState b) {
    if (b.updated.compareTo(a.updated) case final n when n != 0) return n;
    if (b.created.compareTo(a.created) case final n when n != 0) return n;
    return a.id.compareTo(b.id);
  }

  /// Whether each of [terms] is in [c]'s title, its project's name or
  /// path, or its agent's name.
  static bool _matches(ChatState c, List<String> terms) {
    final (name, parent) = folderParts(c.home, scratch: c.scratch);
    return _hasAll([c.shownTitle, name, parent, agentTitle(c.agent)], terms);
  }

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

/// What [chat], which needs the user, asks, in a line: the prompt's own
/// words ([ChatState.pendingAsk]), else what kind of prompt it is, else
/// (from a daemon that doesn't say) only that it waits.
String askWords(ChatState chat) {
  if (!chat.waiting) return "Its pull request's checks failed";
  final ask = chat.pendingAsk;
  if (ask != null && ask.label.isNotEmpty) return ask.label;
  return switch (ask?.kind) {
    PendingAsk_Kind.KIND_PERMISSION => 'Asks for permission',
    PendingAsk_Kind.KIND_QUESTION => 'Has a question',
    _ => 'Waiting for your answer',
  };
}

/// Builds with [daemon]'s [Inbox] for [query], again when the daemon's
/// list changes, or a chat's look does in a way that changes the lists
/// (not at each streamed chunk; a row follows its own chat).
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
  final _chats = <ChatState>{};
  late Inbox _inbox;

  @override
  void initState() {
    super.initState();
    widget.daemon.addListener(_relisted);
    _follow();
  }

  @override
  void didUpdateWidget(InboxBuilder old) {
    super.didUpdateWidget(old);
    if (old.daemon != widget.daemon) {
      old.daemon.removeListener(_relisted);
      widget.daemon.addListener(_relisted);
    }
    _follow();
  }

  @override
  void dispose() {
    widget.daemon.removeListener(_relisted);
    for (final c in _chats) {
      c.look.removeListener(_changed);
    }
    super.dispose();
  }

  /// The list changed, or the link did: follow its chats, and build.
  void _relisted() => setState(_follow);

  void _follow() {
    final now = widget.daemon.chats.values.toSet();
    for (final c in _chats.difference(now)) {
      c.look.removeListener(_changed);
    }
    for (final c in now.difference(_chats)) {
      c.look.addListener(_changed);
    }
    _chats
      ..clear()
      ..addAll(now);
    _inbox = .of(widget.daemon, query: widget.query);
  }

  void _changed() {
    final now = Inbox.of(widget.daemon, query: widget.query);
    if (now != _inbox) setState(() => _inbox = now);
  }

  @override
  Widget build(BuildContext context) => widget.builder(context, _inbox);
}

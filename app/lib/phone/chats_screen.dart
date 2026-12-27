import 'dart:async';

import 'package:nushi/actions/app_actions.dart';
import 'package:nushi/chats/chat.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/motion/slide_list.dart';
import 'package:nushi/motion/slides.dart';
import 'package:nushi/phone/chat_screen.dart';
import 'package:nushi/phone/connection_bar.dart';
import 'package:nushi/phone/inbox.dart';
import 'package:nushi/phone/inbox_parts.dart';
import 'package:nushi/phone/inbox_rows.dart';
import 'package:nushi/phone/inbox_swipe.dart';
import 'package:nushi/phone/new_chat_screen.dart';
import 'package:nushi/phone/phone.dart';
import 'package:nushi/phone/settings_screen.dart';
import 'package:nushi/phone/ui.dart';
import 'package:nushi/theme/theme.dart';

export 'package:nushi/phone/inbox_rows.dart' show ChatRow;

/// The phone's home: the chats as an inbox. The assistant's is first while
/// it's on (ADR 0168), then a card of those that need you, while any does,
/// so one is never at the bottom of a long list; then the rest, as Recent
/// (the last touched first) or Pinned (the daemon's order). At the bottom,
/// by the thumb, the computer it's paired with and New chat.
///
/// It stays under what it opens, so the search, the tab and the place
/// read to are as they were on Back.
class ChatsScreen extends StatefulWidget {
  const new(this.phone, {super.key});

  final Phone phone;

  @override
  State<ChatsScreen> createState() => _ChatsScreenState();
}

class _ChatsScreenState extends State<ChatsScreen> {
  final _query = TextEditingController();
  final _field = FocusNode();
  final _scroll = ScrollController();
  InboxTab _tab = InboxTab.recent;
  bool _searching = false;
  String _asked = ''; // the query the list was last built for
  // Where the list was as the search began, and on which tab.
  (InboxTab, double) _before = (InboxTab.recent, 0);

  @override
  void initState() {
    super.initState();
    _query.addListener(_typed);
  }

  @override
  void dispose() {
    _query.dispose();
    _field.dispose();
    _scroll.dispose();
    super.dispose();
  }

  /// Another query is another list: from its top, and the whole list from
  /// where it was.
  void _typed() {
    final now = _query.text.trim();
    if (now == _asked) return;
    if (_asked.isEmpty && _scroll.hasClients) _before = (_tab, _scroll.offset);
    setState(() => _asked = now);
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (!mounted || !_scroll.hasClients) return;
      final (tab, read) = _before;
      final to = _asked.isEmpty && _tab == tab ? read : 0.0;
      // Not kept within the list's length, which is a guess until the rows
      // there are laid out: the scroll comes back from past its end itself.
      _scroll.jumpTo(to);
    });
  }

  void _close() {
    _field.unfocus();
    _query.clear();
    setState(() => _searching = false);
  }

  /// Opens [chat]. The field lets go first, or Back would bring the
  /// keyboard up again.
  void _open(ChatState chat) {
    _field.unfocus();
    unawaited(openPhoneChat(context, widget.phone, chat));
  }

  void _settings() {
    _field.unfocus();
    Navigator.of(context).push(
      MaterialPageRoute<void>(builder: (_) => SettingsScreen(widget.phone)),
    );
  }

  @override
  Widget build(BuildContext context) {
    final phone = widget.phone;
    final daemon = phone.daemon!;
    // Over the keyboard, the chats need the room the bar takes. The room
    // is what the keyboard leaves, not whether the search is open: closed,
    // the search is gone some frames before the keyboard is.
    final typing = MediaQuery.viewInsetsOf(context).bottom > 0;
    final roomy = phoneRoomy(context);
    return InboxBuilder(
      daemon: daemon,
      query: _asked,
      builder: (context, inbox) => PhoneScreen(
        title: 'Chats',
        large: true,
        actions: [
          if (!_searching)
            PhoneIcon(
              Icons.search,
              label: 'Search chats',
              onTap: () => setState(() => _searching = true),
            ),
          PhoneIcon(
            Icons.settings_outlined,
            label: 'Settings',
            onTap: _settings,
          ),
        ],
        body: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            BarSlide(
              child: _searching
                  ? InboxSearch(
                      controller: _query,
                      focusNode: _field,
                      onClose: _close,
                    )
                  : null,
            ),
            if (roomy) _bars(),
            Expanded(
              child: _list(
                context,
                daemon,
                inbox,
                // Typing there, what's found comes first: only that the
                // link is down, in a line, until the keyboard goes.
                bars: roomy
                    ? null
                    : !typing
                    ? _bars()
                    : daemon.connected
                    ? null
                    : const NotConnected(),
              ),
            ),
          ],
        ),
        bottom: typing
            ? null
            : (_) => InboxBar(
                connected: daemon.connected,
                onDevice: _settings,
                onNew: daemon.connected
                    ? () => newPhoneChat(context, phone)
                    : null,
              ),
      ),
    );
  }

  /// What the link, the daemon's age and an update say, under the header;
  /// where there's little room ([phoneRoomy]), at the top of the list, so they
  /// scroll away and never leave it none.
  Widget _bars() => Column(
    crossAxisAlignment: CrossAxisAlignment.stretch,
    children: [
      ConnectionBar(widget.phone),
      OldDaemonBar(widget.phone),
      UpdateBar(widget.phone),
    ],
  );

  /// What shows with nothing listed. "No chats" only once the list has
  /// come: connected comes first, and said then it showed for a moment
  /// before the chats did. Until it comes, a spinner; the link down, the
  /// bar above says so.
  Widget? _none(BuildContext context, Daemon daemon) {
    if (!daemon.chatsListed) {
      return daemon.connected ? const PhoneSpinner() : null;
    }
    return _muted(context, _asked.isEmpty ? 'No chats' : 'No matching chats');
  }

  Widget _muted(BuildContext context, String text) => Text(
    text,
    textAlign: TextAlign.center,
    style: phoneText(
      context,
      size: 15,
      color: NushiTheme.of(context).t.textMuted,
    ),
  );

  /// The list, in one scroll: the assistant's row and the card of those
  /// that need you, the tabs, and the chosen tab's rows, only those near
  /// the screen built, however many there are.
  Widget _list(
    BuildContext context,
    Daemon daemon,
    Inbox inbox, {
    Widget? bars,
  }) {
    final rest = inbox.rest(_tab);
    final at = {for (final (i, c) in rest.indexed) c.id: i};
    return CustomScrollView(
      controller: _scroll,
      slivers: [
        if (bars != null) SliverToBoxAdapter(child: bars),
        if (inbox.isEmpty)
          SliverFillRemaining(
            hasScrollBody: false,
            child: Center(child: _none(context, daemon)),
          )
        else ...[
          SliverToBoxAdapter(child: _top(daemon, inbox)),
          SliverToBoxAdapter(
            child: InboxTabs(
              tab: _tab,
              onPick: _pick,
              found: _asked.isEmpty ? null : (tab) => inbox.rest(tab).length,
            ),
          ),
          SliverList.builder(
            key: ValueKey(_tab),
            itemCount: rest.length,
            // A chat that moves in the list keeps its row.
            findChildIndexCallback: (key) =>
                at[(key as ValueKey<String>).value],
            itemBuilder: (_, i) => _row(daemon, inbox, rest[i], i),
          ),
          SliverToBoxAdapter(
            child: Padding(
              padding: rest.isEmpty
                  ? const EdgeInsets.fromLTRB(16, 28, 16, 24)
                  : const EdgeInsets.only(bottom: 24),
              child: rest.isEmpty ? _empty(context, inbox) : null,
            ),
          ),
        ],
      ],
    );
  }

  /// The assistant's row and the card of those that need you: few, so all
  /// built, and with motion ([SlideList]). One that starts needing you
  /// grows in, the card with the first, and one that no longer does fades
  /// and folds, the card with the last; at once with Reduce Motion, for
  /// another query's matches, and while a chat's screen is over this one.
  Widget _top(Daemon daemon, Inbox inbox) {
    final unseen = !TickerMode.valuesOf(context).enabled;
    final sections = [
      if (inbox.assistant case final a?)
        ChatRow(
          a,
          key: const ValueKey(#assistant),
          assistant: true,
          onTap: () => _open(a),
        ),
      if (inbox.needs case final needs when needs.isNotEmpty)
        NeedsCard(
          key: const ValueKey(#needs),
          count: needs.length,
          rows: SlideList<Object>(
            unseen: unseen,
            count: needs.length,
            item: (i, _) => _row(daemon, inbox, needs[i], i, needs: true),
          ),
        ),
    ];
    return SlideList<Object>(
      key: ValueKey(_asked),
      unseen: unseen,
      count: sections.length,
      item: (i, _) => sections[i],
    );
  }

  /// Both lists use the same actions. Ask from the screen so a dialog
  /// can outlive a row that scrolls away or moves to another list.
  Widget _row(
    Daemon daemon,
    Inbox inbox,
    ChatState c,
    int i, {
    bool needs = false,
  }) {
    final t = NushiTheme.of(context).t;
    return Lined(
      key: ValueKey(c.id),
      first: i == 0,
      child: InboxSwipe(
        actions: () => chatActions(context, daemon, c),
        background: needs ? t.needsWash : t.base,
        open: () => _open(c),
        row: (tap) => needs
            ? NeedsRow(c, before: inbox.before(c), onTap: tap)
            : ChatRow(
                c,
                pin: _tab == InboxTab.recent,
                before: inbox.before(c),
                onTap: tap,
              ),
      ),
    );
  }

  void _pick(InboxTab tab) => setState(() => _tab = tab);

  /// The tab's emptiness in words and, when a search on Pinned found only
  /// chats that aren't, the way to them: the tab stays the user's choice.
  Widget _empty(BuildContext context, Inbox inbox) {
    final n = inbox.recent.length;
    return Column(
      children: [
        _muted(context, _noRest(inbox)),
        if (_asked.isNotEmpty && _tab == InboxTab.pinned && n > 0)
          PhoneLink(
            n == 1 ? 'Show 1 match in Recent' : 'Show $n matches in Recent',
            onTap: () => _pick(InboxTab.recent),
          ),
      ],
    );
  }

  /// Why the tab is empty under a list that isn't.
  String _noRest(Inbox inbox) => switch (_tab) {
    _ when _asked.isNotEmpty =>
      _tab == InboxTab.pinned ? 'No matching pinned chats' : 'No other matches',
    .pinned when inbox.needs.any((c) => c.pin > 0) => 'No other pinned chats',
    .pinned => 'No pinned chats',
    .recent => 'No other chats',
  };
}

/// Opens [chat] on its own screen; the daemon knows it shows, so no push
/// comes for it meanwhile. Opened over another chat's screen (a fork, a
/// new chat from an expired one's bar), Back opens that one again: it is
/// selected, so it loads after a reconnect, and the daemon knows it shows.
Future<void> openPhoneChat(
  BuildContext context,
  Phone phone,
  ChatState chat,
) async {
  phone.open(chat.id);
  phone.onScreen.add(chat.id);
  try {
    await Navigator.of(context)
        .push(MaterialPageRoute<void>(builder: (_) => ChatScreen(phone, chat)));
  } finally {
    phone.onScreen.removeAt(phone.onScreen.lastIndexOf(chat.id));
  }
  final d = phone.daemon;
  final selected = d?.selectedId;
  if (selected != null && selected != chat.id) return; // another opened since
  if (phone.onScreen.lastOrNull case final under?
      when d?.chatOf(under) != null) {
    phone.open(under);
    return;
  }
  d?.selectedId = null;
  unawaited(phone.view(null));
}

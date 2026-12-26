import 'dart:async';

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
import 'package:nushi/phone/new_chat_screen.dart';
import 'package:nushi/phone/phone.dart';
import 'package:nushi/phone/settings_screen.dart';
import 'package:nushi/phone/ui.dart';
import 'package:nushi/theme/theme.dart';

export 'package:nushi/phone/inbox_rows.dart' show ChatRow;

/// The phone's home: the chats as an inbox. The assistant's is first while
/// it's on (ADR 0168), then a card of those that need you, each with what
/// it asks, so one is never at the bottom of a long list; then the rest,
/// as Recent (the last touched first) or Pinned (the daemon's order). At
/// the bottom, by the thumb, the computer it's paired with and New chat.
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
  double _before = 0; // where the list was as the search began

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
    if (_asked.isEmpty && _scroll.hasClients) _before = _scroll.offset;
    setState(() => _asked = now);
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (!mounted || !_scroll.hasClients) return;
      final to = _asked.isEmpty ? _before : 0.0;
      _scroll.jumpTo(to.clamp(0, _scroll.position.maxScrollExtent));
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
    // Over the keyboard, the matches need the room the bar takes.
    final typing = _searching && MediaQuery.viewInsetsOf(context).bottom > 0;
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
            ConnectionBar(phone),
            OldDaemonBar(phone),
            UpdateBar(phone),
            Expanded(
              child: inbox.isEmpty
                  ? Center(child: _none(context, daemon))
                  : ListView(
                      controller: _scroll,
                      padding: const EdgeInsets.only(bottom: 24),
                      children: [_sections(context, inbox)],
                    ),
            ),
          ],
        ),
        bottom: typing
            ? null
            : InboxBar(
                connected: daemon.connected,
                onDevice: _settings,
                onNew: daemon.connected
                    ? () => newPhoneChat(context, phone)
                    : null,
              ),
      ),
    );
  }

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

  /// The list's sections: one, or a row, that comes grows in, one that
  /// goes fades and folds ([SlideList]), so a chat that starts needing you
  /// leaves the list and comes into the card, which grows in with it and
  /// folds once none does. With Reduce Motion they come and go at once.
  /// Another query's matches, and the other tab's chats, show at once.
  Widget _sections(BuildContext context, Inbox inbox) {
    final rest = inbox.rest(_tab);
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
          rows: _rows(
            needs,
            (c) => NeedsRow(
              c,
              twin: inbox.twins[c.home] ?? '',
              onTap: () => _open(c),
            ),
          ),
        ),
      Column(
        key: const ValueKey(#rest),
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          InboxTabs(tab: _tab, onPick: (tab) => setState(() => _tab = tab)),
          KeyedSubtree(
            key: ValueKey(_tab),
            child: _rows(
              rest,
              (c) => ChatRow(
                c,
                pin: _tab == InboxTab.recent,
                twin: inbox.twins[c.home] ?? '',
                onTap: () => _open(c),
              ),
            ),
          ),
          if (rest.isEmpty)
            Padding(
              padding: const EdgeInsets.fromLTRB(16, 28, 16, 0),
              child: _muted(context, _noRest(inbox)),
            ),
        ],
      ),
    ];
    return SlideList<Object>(
      key: ValueKey(_asked),
      count: sections.length,
      item: (i, _) => sections[i],
    );
  }

  Widget _rows(List<ChatState> chats, Widget Function(ChatState chat) row) =>
      SlideList<Object>(
        count: chats.length,
        item: (i, _) => Lined(
          key: ValueKey(chats[i].id),
          first: i == 0,
          child: row(chats[i]),
        ),
      );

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

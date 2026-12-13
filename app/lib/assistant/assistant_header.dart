import 'package:nushi/actions/acts.dart' show findKey;
import 'package:nushi/assistant/assistant_menu.dart';
import 'package:nushi/chats/chat.dart';
import 'package:nushi/chats/phase_pill.dart';
import 'package:nushi/controls/plain_tabs.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/keys/keys.dart';
import 'package:nushi/motion/slides.dart';
import 'package:nushi/theme/theme.dart';
import 'package:nushi/window/beside.dart';
import 'package:nushi/window/panes.dart';

/// The words of the assistant's pages, as its tabs say them.
String assistantPageName(AssistantPage page) => switch (page) {
  AssistantPage.today => 'Today',
  AssistantPage.schedules => 'Schedules',
};

/// Find in the assistant's [chat], from its place on [page] (its header's
/// Find, ⌘F): on Today its find bar opens; from another page Today comes
/// first, and the bar opens once it's built.
void findInAssistant(Daemon daemon, ChatState chat, AssistantPage page) {
  if (page == AssistantPage.today) return chat.find.open();
  daemon.go(const AssistantPlace(AssistantPage.today));
  WidgetsBinding.instance.addPostFrameCallback((_) => chat.find.open());
}

/// The assistant's header (ADR 0168), over its place: "Assistant", its
/// pages' tabs (Today, Schedules), then its chat's state as a pill, Find
/// and ⋯ (Open home in Files, its agent, Turn off). The tabs stay put
/// and keep their words as they're pressed.
class AssistantHeader extends StatelessWidget {
  const new({
    required this.chat,
    required this.daemon,
    required this.page,
    super.key,
  });

  /// The assistant's chat.
  final ChatState chat;
  final Daemon daemon;
  final AssistantPage page;

  void _go(AssistantPage to) => daemon.go(AssistantPlace(to));

  void _find() => findInAssistant(daemon, chat, page);

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final findTip = withKey('Find in the chat', keyLabel(findKey));
    return PaneHeader(
      plain: true,
      end: PaneHeader.buttonsEnd,
      lead: Row(
        children: [
          Text(
            'Assistant',
            maxLines: 1,
            style: theme.ui(t.text, size: 14, weight: FontWeight.w600),
          ),
          const SizedBox(width: 20),
          Flexible(
            child: SingleChildScrollView(
              scrollDirection: Axis.horizontal,
              child: PlainTabs(
                value: page,
                fill: true,
                tabs: [
                  for (final p in AssistantPage.values)
                    (p, assistantPageName(p)),
                ],
                onChanged: _go,
              ),
            ),
          ),
        ],
      ),
      // The rest ends where the panes beside the place start: it
      // glides with them as they come and go (ADR 0123).
      child: Glide(
        token: Beside.glideOf(context),
        scene: Beside.sceneOf(context),
        child: Row(
          mainAxisSize: MainAxisSize.min,
          children: [
            const SizedBox(width: NushiTheme.barGap),
            // Only its state rebuilds it, not every item.
            ListenableBuilder(
              listenable: chat.look,
              builder: (context, _) => PhasePill(chat.phase),
            ),
            const SizedBox(width: NushiTheme.barGap),
            Button(
              label: 'Find',
              icon: Icons.search,
              hint: keyLabel(findKey),
              tooltip: findTip,
              onPressed: _find,
            ),
            const SizedBox(width: NushiTheme.iconGap),
            MenuIcon.line(
              LineIcon.more,
              tooltip: 'Assistant menu',
              padding: IconTap.header,
              filter: false,
              entries: assistantMenu(context, daemon, chat),
            ),
          ],
        ),
      ),
    );
  }
}

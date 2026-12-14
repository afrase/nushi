import 'package:nushi/actions/acts.dart' show findKey;
import 'package:nushi/assistant/assistant_menu.dart';
import 'package:nushi/chats/chat.dart';
import 'package:nushi/chats/phase_pill.dart';
import 'package:nushi/controls/menu.dart';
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
  AssistantPage.todo => 'To do',
  AssistantPage.schedules => 'Schedules',
  AssistantPage.memory => 'Memory',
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
/// pages' tabs (Today, To do where it shows, Schedules, Memory), then its
/// chat's state as a pill, Find and ⋯ ([assistantMenu]). The tabs stay
/// put and keep their words as they're pressed. Narrower than
/// [narrowUnder] the tabs are a menu field ("Today ▾") and Find its icon
/// alone.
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

  /// The header's width under which its tabs fold into a menu field and
  /// Find into its icon: the four tabs and the state's widest pill need
  /// about 610.
  static const narrowUnder = 640.0;

  void _go(AssistantPage to) => daemon.go(AssistantPlace(to));

  void _find() => findInAssistant(daemon, chat, page);

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final pages = daemon.assistantPages;
    final page = daemon.shownPage(this.page);
    return LayoutBuilder(
      builder: (context, box) {
        final narrow = box.maxWidth < narrowUnder;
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
              SizedBox(width: narrow ? NushiTheme.barGap : 20),
              if (narrow)
                MenuField(
                  compact: true,
                  tooltip: 'Pages',
                  entries: [
                    for (final p in pages)
                      MenuEntry(
                        assistantPageName(p),
                        checked: p == page,
                        onPick: () => _go(p),
                      ),
                  ],
                  label: Text(assistantPageName(page)),
                )
              else
                Flexible(
                  child: SingleChildScrollView(
                    scrollDirection: Axis.horizontal,
                    child: PlainTabs(
                      value: page,
                      fill: true,
                      tabs: [for (final p in pages) (p, assistantPageName(p))],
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
                SizedBox(width: narrow ? 6 : NushiTheme.barGap),
                if (narrow)
                  IconTap(
                    Icons.search,
                    tooltip: findTip,
                    padding: IconTap.header,
                    onTap: _find,
                  )
                else
                  Button(
                    label: 'Find',
                    icon: Icons.search,
                    hint: keyLabel(findKey),
                    tooltip: findTip,
                    onPressed: _find,
                  ),
                const SizedBox(width: NushiTheme.iconGap),
                // Its Offers row follows the assistant as it changes.
                ValueListenableBuilder(
                  valueListenable: daemon.assistant,
                  builder: (context, _, _) => MenuIcon.line(
                    LineIcon.more,
                    tooltip: 'Assistant menu',
                    padding: IconTap.header,
                    filter: false,
                    entries: assistantMenu(context, daemon, chat),
                  ),
                ),
              ],
            ),
          ),
        );
      },
    );
  }
}

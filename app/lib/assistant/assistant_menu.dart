import 'package:nushi/assistant/assistant_turn_off.dart';
import 'package:nushi/chats/chat.dart';
import 'package:nushi/controls/menu.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/files/files_pane.dart' show showInFiles;
import 'package:nushi/flutter_ui.dart';

/// The assistant header's ⋯ (ADR 0168): its home in the Files pane beside
/// the place, its agent (Settings › Assistant, where it's set), and Turn
/// off, which asks first. [chat] is the assistant's.
List<MenuEntry> assistantMenu(
  BuildContext context,
  Daemon daemon,
  ChatState chat,
) => [
  MenuEntry(
    'Open home in Files',
    line: LineIcon.folder,
    onPick: () => showInFiles(chat, ''),
  ),
  MenuEntry(
    'Agent: ${chat.agentName}',
    icon: Icons.settings_outlined,
    onPick: () => daemon.openSettings(section: SettingsSection.assistant),
  ),
  MenuEntry.divider,
  MenuEntry(
    'Turn off assistant…',
    icon: Icons.power_settings_new,
    onPick: () => turnOffAssistant(context, daemon),
  ),
];

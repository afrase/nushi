import 'package:nushi/alerts/alerts.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/native/conventions.dart';
import 'package:nushi/native/native.dart';
import 'package:nushi/settings/settings.dart';
import 'package:nushi/settings/settings_rows.dart';
import 'package:nushi/theme/theme.dart';

/// Settings › General's Notifications: each kind on or off, the sound and
/// the app icon's badge (`alerts.dart`), in the platform's words; and, when
/// the system has them off for Nushi, a way to its settings. They're shown
/// while Nushi isn't the app in front, or for a chat other than the one
/// showing; a click opens the chat.
class NotificationsGroup extends StatefulWidget {
  const new({super.key});

  @override
  State<NotificationsGroup> createState() => _NotificationsGroupState();
}

class _NotificationsGroupState extends State<NotificationsGroup> {
  NotifyPermission? _allowed;

  @override
  void initState() {
    super.initState();
    alertsAllowed().then((a) {
      if (mounted) setState(() => _allowed = a);
    }).ignore();
  }

  @override
  Widget build(BuildContext context) {
    final t = NushiTheme.of(context).t;
    final words = conventions;
    SettingsRow row(
      String label,
      String? text,
      ValueNotifier<bool> on,
      String setting,
    ) => SettingsRow(
      label,
      setting: setting,
      description: text,
      control: SettingsSwitch(value: on.value, onChanged: (v) => on.value = v),
    );
    return ListenableBuilder(
      listenable: Listenable.merge([
        alertNeedsYou,
        alertFinished,
        alertFailed,
        alertSound,
        dockBadge,
      ]),
      builder: (context, _) => SettingsGroup(
        title: 'Notifications',
        footer: const Text('Only for chats you aren’t looking at.'),
        children: [
          if (_allowed == NotifyPermission.denied)
            SettingsRow(
              'Off in ${words.system}',
              description: '${words.system} has notifications off for Nushi.',
              descriptionColor: t.needs,
              control: Button(
                label: 'Open Notifications…',
                onPressed: () => native.alerts.openSettings(),
              ),
            ),
          row(
            'A chat needs you',
            'A permission prompt or a question.',
            alertNeedsYou,
            'notifications.chatNeedsYou',
          ),
          row(
            'A turn ends',
            'Or a workflow finishes.',
            alertFinished,
            'notifications.turnEnds',
          ),
          row(
            'A turn fails',
            'An error, the agent quit mid-turn, or a workflow failed or '
                'stopped.',
            alertFailed,
            'notifications.turnFails',
          ),
          row('Sound', null, alertSound, 'notifications.sound'),
          row(
            words.badge,
            'Chats that need you.',
            dockBadge,
            'notifications.badge',
          ),
        ],
      ),
    );
  }
}

import 'package:nushi/assistant/assistant_menu.dart'
    show offersOffToast, offersOnToast;
import 'package:nushi/chats/panel_widgets.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/theme/theme.dart';

/// What Today's Offers card says while offers are off (spec 2.12).
const offersOffWords =
    'Offers are off. Replies end without them. You can also say '
    '“offer things again”.';

/// Today's Offers card (spec 9.3, lean call 14): shown only while the
/// assistant's offers are off, with Turn on, or while its `options.json`
/// doesn't read, with the daemon's words and Restore, which writes the
/// last good value back; null otherwise, and Today's column leaves it out.
/// Each press says what it did in the menu's toast.
PanelWidget? offersCard(Daemon daemon) {
  final a = daemon.assistant.value;
  if (a == null || !a.on || !daemon.hasAssistantBeta2) return null;
  const title = 'Offers';
  if (a.offersProblem.isNotEmpty) {
    return PanelWidget(
      title: title,
      summary: const _Folded("Can't read", crashed: true),
      rows: [
        (
          null,
          _Line(
            icon: Icons.error_outline,
            words: a.offersProblem,
            crashed: true,
            action: 'Restore',
            on: !a.offersOff,
            daemon: daemon,
          ),
        ),
      ],
    );
  }
  if (!a.offersOff) return null;
  return PanelWidget(
    title: title,
    summary: const _Folded('Off'),
    rows: [
      (
        null,
        _Line(
          icon: Icons.notifications_off_outlined,
          words: offersOffWords,
          action: 'Turn on',
          on: true,
          daemon: daemon,
        ),
      ),
    ],
  );
}

/// The folded card's word for its state.
class _Folded extends StatelessWidget {
  const new(this.words, {this.crashed = false});

  final String words;
  final bool crashed;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    return Text(words, style: theme.ui(crashed ? t.crashed : t.needs));
  }
}

/// The card's line: its [icon] and [words], and under them [action], which
/// sets offers [on] and says so in a toast.
class _Line extends StatelessWidget {
  const new({
    required this.icon,
    required this.words,
    required this.action,
    required this.on,
    required this.daemon,
    this.crashed = false,
  });

  final IconData icon;
  final String words;
  final String action;
  final bool on;
  final Daemon daemon;
  final bool crashed;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final ink = crashed ? t.crashed : t.textSecondary;
    final toasts = Toasts.maybeOf(context);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      spacing: 8,
      children: [
        Row(
          crossAxisAlignment: CrossAxisAlignment.start,
          spacing: 8,
          children: [
            Padding(
              padding: const EdgeInsets.only(top: 2),
              child: Icon(icon, size: 14, color: ink),
            ),
            Expanded(child: Text(words, style: theme.ui(ink))),
          ],
        ),
        Button(
          label: action,
          runningLabel: action,
          onPressed: () async {
            await daemon.setAssistantOffers(on: on);
            showToast(toasts, on ? offersOnToast : offersOffToast);
          },
        ),
      ],
    );
  }
}

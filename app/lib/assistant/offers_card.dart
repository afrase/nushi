import 'package:nushi/assistant/assistant_menu.dart'
    show offersOffToast, offersOnToast;
import 'package:nushi/chats/panel_widgets.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/theme/theme.dart';

/// Today's Offers card (spec 9.3, lean call 14): shown only while the
/// assistant's `options.json` doesn't read, with the daemon's words and
/// Restore, which writes the last good value back; null otherwise, and
/// Today's column leaves it out. Offers switched off show in Settings and
/// the place's ⋯, not here. Restore says what it did in the menu's toast.
PanelWidget? offersCard(Daemon daemon) {
  final a = daemon.assistant.value;
  if (a == null || !a.on || !daemon.hasAssistantBeta2) return null;
  if (a.offersProblem.isEmpty) return null;
  return PanelWidget(
    title: 'Offers',
    summary: const _Folded("Can't read"),
    rows: [
      (null, _Line(words: a.offersProblem, on: !a.offersOff, daemon: daemon)),
    ],
  );
}

/// The folded card's word for its state.
class _Folded extends StatelessWidget {
  const new(this.words);

  final String words;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    return Text(words, style: theme.ui(theme.t.crashed));
  }
}

/// The card's line: why the file doesn't read ([words]), and under them
/// Restore, which writes offers [on] back and says so in a toast.
class _Line extends StatelessWidget {
  const new({required this.words, required this.on, required this.daemon});

  final String words;
  final bool on;
  final Daemon daemon;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final ink = theme.t.crashed;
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
              child: Icon(Icons.error_outline, size: 14, color: ink),
            ),
            Expanded(child: Text(words, style: theme.ui(ink))),
          ],
        ),
        Button(
          label: 'Restore',
          runningLabel: 'Restore',
          onPressed: () async {
            await daemon.setAssistantOffers(on: on);
            showToast(toasts, on ? offersOnToast : offersOffToast);
          },
        ),
      ],
    );
  }
}

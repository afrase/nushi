import 'package:nushi/agents/trust_card.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/phone/ui.dart';
import 'package:nushi/theme/theme.dart';

/// What a folder's code runs: each thing, its file (from the folder), and
/// its command, a line of its own, as the Mac's trust card shows it.
class TrustRuns extends StatelessWidget {
  const new(this.ask, {super.key});

  final TrustAsk ask;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    return SingleChildScrollView(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        spacing: 8,
        children: [
          Text(
            ask.holdsBack
                ? heldBackWords(ask)
                : 'This folder brings code for it to run:',
            style: phoneText(context, size: 15),
          ),
          for (final FolderRun r in ask.runs)
            Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              spacing: 2,
              children: [
                Text(
                  '${r.what} (${trustFileShown(ask, r.file)})',
                  style: phoneText(context, size: 15),
                ),
                if (r.command.isNotEmpty)
                  Padding(
                    padding: const EdgeInsets.only(left: 12),
                    child: Text(
                      r.command,
                      style: theme.code(t.textSecondary, size: 12),
                    ),
                  ),
              ],
            ),
        ],
      ),
    );
  }
}

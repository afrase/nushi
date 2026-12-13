import 'package:nushi/chats/chat.dart';
import 'package:nushi/controls/controls.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/theme/theme.dart';

/// Whether the schedule [item] offers ran after it in [chat]: a later
/// message of that schedule (its `scheduled` name), quiet or not.
bool missedRunRan(ChatState chat, Item item) {
  final at = chat.items.indexWhere((it) => it.id == item.id);
  if (at < 0) return false;
  return chat.items
      .skip(at + 1)
      .any(
        (it) =>
            it.kind == ItemKind.ITEM_KIND_USER_MESSAGE &&
            it.scheduled == item.scheduled,
      );
}

/// A schedule's missed run, offered in the assistant's chat (ADR 0168,
/// spec 6.4): a chip with the clock and what it says ("Morning prep did
/// not run at 08:47. Run it now?"), and on the Mac **Run now**, its one
/// option, which runs the schedule in its file. The daemon keeps one per
/// schedule. Once a later run of it shows, Run now shows pressed and the
/// chip quiet. The phone has its words alone, as a line that wraps whole
/// on a narrow screen: Run now is the Mac's call.
class MissedRunOffer extends StatefulWidget {
  const new(this.item, this.chat, this.daemon, {super.key});

  final Item item;
  final ChatState chat;
  final Daemon daemon;

  @override
  State<MissedRunOffer> createState() => _MissedRunOfferState();
}

class _MissedRunOfferState extends State<MissedRunOffer> {
  /// Run now went through here; its run may not show in the chat yet.
  var _ran = false;

  Future<void> _run(String file) async {
    await widget.daemon.runScheduleNow(file);
    if (mounted) setState(() => _ran = true);
  }

  @override
  Widget build(BuildContext context) => ListenableBuilder(
    listenable: widget.chat,
    builder: (context, _) {
      final item = widget.item;
      final ran = _ran || missedRunRan(widget.chat, item);
      final file = item.options.firstOrNull?.id ?? '';
      if (widget.daemon.remote || file.isEmpty) return _Line(item, ran: ran);
      return Align(
        alignment: Alignment.centerLeft,
        child: Wrap(
          spacing: 8,
          runSpacing: 6,
          crossAxisAlignment: WrapCrossAlignment.center,
          children: [
            NotePill(
              item.text,
              icon: Icons.schedule,
              tip: item.text,
              tone: ran ? NoteTone.quiet : NoteTone.needs,
            ),
            PillButton(
              label: 'Run now',
              small: true,
              done: ran,
              tooltip: ran ? '${item.scheduled} ran after this' : '',
              onPressed: () => _run(file),
            ),
          ],
        ),
      );
    },
  );
}

/// The offer without Run now (the phone's): the clock and its words, in
/// the needs ink until the schedule ran, wrapping rather than cut.
class _Line extends StatelessWidget {
  const new(this.item, {required this.ran});

  final Item item;
  final bool ran;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final ink = ran ? theme.t.textMuted : theme.t.needs;
    return Row(
      spacing: 6,
      children: [
        Icon(Icons.schedule, size: 14, color: ink),
        Expanded(child: Text(item.text, style: theme.ui(ink, size: 12))),
      ],
    );
  }
}

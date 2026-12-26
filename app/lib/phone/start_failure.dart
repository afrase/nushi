import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/phone/groups.dart';
import 'package:nushi/phone/thumb_scroll.dart';
import 'package:nushi/theme/theme.dart';

/// Why New chat's start failed, at the foot of the lists and over them: a
/// failure's toast to look at, but the screen's own, so it goes with the
/// screen or the next start and no other. An agent's own words can be long:
/// they scroll in the room there is, their × beside them, and never cover
/// Start chat, which tries again.
class StartFailure extends StatelessWidget {
  const new(this.why, {required this.onClose, super.key});

  final String why;
  final VoidCallback onClose;

  /// The most of a tall screen it takes from the lists.
  static const _most = 300.0;

  @override
  Widget build(BuildContext context) => Align(
    alignment: Alignment.bottomCenter,
    child: ConstrainedBox(
      constraints: const BoxConstraints(
        maxWidth: PhoneGroup.widest,
        maxHeight: _most,
      ),
      child: Padding(
        padding: const EdgeInsets.all(8),
        child: ToastCard(
          failed: true,
          child: Row(
            spacing: 8,
            children: [
              Icon(
                Icons.error_outline,
                size: 16,
                color: NushiTheme.of(context).t.crashed,
              ),
              Expanded(child: ThumbScroll(child: Text(why))),
              IconTap(
                Icons.close,
                size: 14,
                tooltip: 'Dismiss',
                onTap: onClose,
              ),
            ],
          ),
        ),
      ),
    ),
  );
}

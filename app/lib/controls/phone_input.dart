import 'package:nushi/controls/browser_field_stub.dart'
    if (dart.library.js_interop) 'package:nushi/controls/browser_field_web.dart';
import 'package:nushi/controls/browser_line_stub.dart'
    if (dart.library.js_interop) 'package:nushi/controls/browser_line_web.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/theme/theme.dart';

/// Use the field's controller, decoration and actions on both platforms,
/// but let the phone's browser draw and edit the text (ADR 0175).
extension PhoneInput on TextField {
  /// [label] names a field without a hint. A menu's own filter [inMenu]
  /// stays touchable while the menu covers the fields below it.
  Widget nativeOnPhone(
    BuildContext context, {
    String? label,
    bool inMenu = false,
  }) {
    if (!TouchTargets.of(context)) return this;
    if (maxLines != 1) return browserArea(this);
    return browserLine(this, label: label, inMenu: inMenu);
  }
}

/// One measure for a multiline field, its buttons and the height the
/// phone's composer reserves above the keyboard.
abstract final class PhoneArea {
  /// The text's size.
  static const textSize = 14.0;

  /// A line of the box: a finger's height, or the text's where it's
  /// larger. The buttons are centred on one, the last.
  static double lineHeight(BuildContext context) {
    final text = textHeight(context) + 2 * _pad;
    return text < TouchTargets.size ? TouchTargets.size : text;
  }

  /// A line of the text itself.
  static double textHeight(BuildContext context) {
    final theme = NushiTheme.of(context);
    final style = theme.ui(theme.t.text, size: textSize);
    return MediaQuery.textScalerOf(context).scale(textSize) * style.height!;
  }

  static const _pad = 6.0;
}

/// Keep the same scrollable layout as the phone rotates, so the browser
/// keeps its selection. Use the keyboard's reported height directly:
/// animating from the old height can squeeze a dialog to nothing.
Widget textDialog(
  BuildContext context,
  String title,
  Widget content,
  List<Widget> actions,
) {
  final phone = TouchTargets.of(context);
  final dialog = nushiDialog(title, content, actions, tight: phone);
  if (!phone) return dialog;
  return Padding(
    padding: EdgeInsets.only(bottom: MediaQuery.viewInsetsOf(context).bottom),
    child: MediaQuery.removeViewInsets(
      context: context,
      removeBottom: true,
      child: NotificationListener<ScrollMetricsNotification>(
        // The keyboard can get shorter on rotation even as the dialog
        // loses room. Reveal the editor when its viewport shrinks or the
        // reply grows, not on a scroll the user made.
        onNotification: (n) {
          if (n.depth == 0 && n.metrics.extentAfter > 0) {
            final focus = FocusScope.of(context).focusedChild;
            focus?.context?.findRenderObject()?.showOnScreen();
          }
          return false;
        },
        child: dialog,
      ),
    ),
  );
}

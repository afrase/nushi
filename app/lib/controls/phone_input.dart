import 'package:nushi/controls/browser_line_stub.dart'
    if (dart.library.js_interop) 'package:nushi/controls/browser_line_web.dart';
import 'package:nushi/controls/controls.dart';
import 'package:nushi/flutter_ui.dart';

/// Use the field's controller, decoration and actions on both platforms,
/// but let the phone's browser draw and edit the text (ADR 0175).
extension PhoneInput on TextField {
  /// [label] names a field without a hint. A menu's own filter [inMenu]
  /// stays touchable while the menu covers the fields below it.
  Widget nativeOnPhone(
    BuildContext context, {
    String? label,
    bool inMenu = false,
  }) => TouchTargets.of(context)
      ? browserLine(this, label: label, inMenu: inMenu)
      : this;
}

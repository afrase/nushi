import 'package:nushi/flutter_ui.dart';

/// Phone widget tests and renders use the Flutter field on the VM.
Widget? browserField(
  TextEditingController text,
  FocusNode focus, {
  required String hint,
  required bool locked,
  required int lines,
}) => null;

/// Decorated multiline fields have the same fallback as single lines.
Widget browserArea(TextField field) => field;

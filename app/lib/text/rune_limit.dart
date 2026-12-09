import 'dart:math' as math;

import 'package:flutter/services.dart';

/// A field's limit of [max] characters, each counted as one Unicode code
/// point, as the settings file's list counts a string's `maxLength` (Go's
/// runes; an emoji made of several, a flag, counts as each of them). As
/// Flutter's length limit does, an edit that would go past it is cut at
/// the limit, and one typed at the limit is refused.
final class RuneLimit extends TextInputFormatter {
  const new(this.max);

  final int max;

  @override
  TextEditingValue formatEditUpdate(
    TextEditingValue oldValue,
    TextEditingValue newValue,
  ) {
    if (newValue.text.runes.length <= max) return newValue;
    if (oldValue.text.runes.length >= max) return oldValue;
    final text = String.fromCharCodes(newValue.text.runes.take(max));
    return TextEditingValue(
      text: text,
      selection: TextSelection.collapsed(
        offset: math.min(newValue.selection.extentOffset, text.length),
      ),
    );
  }
}

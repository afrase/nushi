import 'package:nushi/flutter_ui.dart';
import 'package:nushi/theme/theme.dart';

/// Style the daemon's words without changing them. The same plain text
/// names a background task and is available to accessibility tools.
TextSpan commandLabel(String text, NushiTheme theme, TextStyle code) {
  final t = theme.t;
  final words = theme.ui(t.textSecondary);
  if (text.startsWith('Shell script')) {
    return TextSpan(text: text, style: words);
  }
  if (!_activity.hasMatch(text)) return TextSpan(text: text, style: code);
  final spans = <TextSpan>[];
  var start = 0;
  for (final match in _prose.allMatches(text)) {
    if (match.start > start) {
      spans.add(
        TextSpan(text: text.substring(start, match.start), style: code),
      );
    }
    final part = match[0]!;
    if (match[1] != null) {
      // Keep the number beside its unit when the count wraps on a phone.
      final gap = part.lastIndexOf(' ');
      final label = part.replaceRange(gap, gap + 1, '\u00a0');
      spans.add(TextSpan(text: label, style: theme.ui(t.textMuted, size: 12)));
    } else {
      spans.add(TextSpan(text: part, style: words));
    }
    start = match.end;
  }
  if (start < text.length) {
    spans.add(TextSpan(text: text.substring(start), style: code));
  }
  return TextSpan(children: spans);
}

final _activity = RegExp(
  r'^(?:Read |Search for |List files\b|Python[ :,]|\d+ searches\b)',
);
// Recognize the connective words only for styling. The daemon owns the
// wording, including targets and counts. Leave unknown summaries as code.
final _prose = RegExp(
  r'((?:^|, )\d+ (?:searches|lines?)\b)'
  r'|^Python(?:: | # ).*?(?=, \d+ lines?$|$)'
  '|(?:^|, )(?:Read |Search for |List files(?: in )?|Python(?: mentions | )?)'
  r'| and (?:\d+ more files)?| in ',
);

/// The running-call line should not reintroduce the long shell command
/// or say “Running Read”. Older daemons send no summary.
String commandDoing(String summary, String title) {
  if (summary.isEmpty) return 'Running $title';
  if (summary.startsWith('Read ')) {
    return summary.replaceFirst('Read ', 'Reading ');
  }
  if (summary.startsWith('Search for ')) {
    return summary.replaceFirst('Search ', 'Searching ');
  }
  if (summary.startsWith('List files')) {
    return summary.replaceFirst('List ', 'Listing ');
  }
  return 'Running $summary';
}

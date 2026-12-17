import 'package:nushi/composer/composer_marks.dart' show MarkSpan;
import 'package:nushi/text/plain_text.dart';

/// A word of the prompt that spell check looks at, and where it is in it.
typedef SpellWord = ({int start, int end, String word});

/// Code in backticks or fences, closed or not: a fence goes to the next
/// run as long (a block the box lengthened holds shorter ones).
final _code = RegExp(r'(`{3,})[\s\S]*?(?:\1|$)|`[^`\n]*`?');

/// What might be a word: anything between spaces and punctuation that never
/// sits inside one.
final _chunk = RegExp(r'[^\s,;!?()"\[\]{}<>]+');

/// A path, a flag, a mention, a variable or a URL.
final _notProse = RegExp(r'^[/@#~$\-]|://');

/// Punctuation at a word's ends. Digits stay, so `sha256` and `2nd` count as
/// having digits, not as `sha` and `nd`.
final _leading = RegExp('^[^A-Za-z0-9]+');
final _trailing = RegExp(r'[^A-Za-z0-9]+$');
final _notWord = RegExp(r"[^A-Za-z'’\-]");
final _capital = RegExp('[A-Z]');
final _agentWord = RegExp("[A-Za-z][A-Za-z'’]*");

/// The words of [text] worth checking, in order: not code, paths, flags,
/// mentions, names or anything else that isn't prose. A prompt is full of
/// those, and a flag on one is noise, so all that's left alone: words with
/// digits, dots, underscores or colons inside, camelCase and ALLCAPS, words
/// under three letters, and capitalized words mid-sentence, which are
/// probably names. A hyphenated word counts part by part.
///
/// [marked] is the code the box draws, in order (`codeOf`): a `~~~`
/// block's too, and a block holding a shorter fence, which the backticks
/// alone don't tell. Backticks are read only outside it, for code still
/// open.
List<SpellWord> scanWords(String text, [List<MarkSpan> marked = const []]) {
  final code = [
    for (final m in marked) (m.start, m.end),
    for (final m in _code.allMatches(_blanked(text, marked))) (m.start, m.end),
  ]..sort((a, b) => a.$1 - b.$1);
  final words = <SpellWord>[];
  var block = 0; // both are in the text's order, so one pass through each
  for (final m in _chunk.allMatches(text)) {
    while (block < code.length && code[block].$2 <= m.start) {
      block++;
    }
    if (block < code.length && code[block].$1 < m.end) continue;
    final chunk = m[0]!;
    if (_notProse.hasMatch(chunk)) continue;
    final kept = chunk.replaceFirst(_leading, '');
    final trimmed = kept.replaceFirst(_trailing, '');
    if (trimmed.isEmpty || _notWord.hasMatch(trimmed)) continue;
    var from = m.start + chunk.length - kept.length;
    for (final part in trimmed.split('-')) {
      final start = from;
      from += part.length + 1;
      if (part.length < 3 || _capital.hasMatch(part.substring(1))) continue;
      if (_capital.hasMatch(part[0]) && !sentenceStart(text, start)) continue;
      words.add((start: start, end: start + part.length, word: part));
    }
  }
  return words;
}

/// [text] with [code]'s runs blanked, its line breaks kept: what's left
/// to read backticks in.
String _blanked(String text, List<MarkSpan> code) {
  if (code.isEmpty) return text;
  final out = StringBuffer();
  var at = 0;
  for (final m in code) {
    if (m.start < at || m.end > text.length) continue;
    out
      ..write(text.substring(at, m.start))
      ..write(text.substring(m.start, m.end).replaceAll(_notBreak, ' '));
    at = m.end;
  }
  out.write(text.substring(at));
  return out.toString();
}

final _notBreak = RegExp(r'[^\n]');

/// Whether what's at [at] in [text] starts a sentence: the text's start, or
/// after `.`, `!`, `?`, `:` or a new line, with spaces between at most.
bool sentenceStart(String text, int at) {
  var i = at;
  while (i > 0 && (text[i - 1] == ' ' || text[i - 1] == '\t')) {
    i--;
  }
  return i == 0 || '.!?:\n'.contains(text[i - 1]);
}

/// [word] as sets of known words hold it: its case and curly apostrophes
/// don't matter.
String knownForm(String word) => word.toLowerCase().replaceAll('’', "'");

/// The words of [messages], each in its [knownForm].
Set<String> wordsOf(Iterable<String> messages) => {
  for (final text in messages)
    for (final m in _agentWord.allMatches(text)) knownForm(m[0]!),
};

/// [fix] in [word]'s shape: capitalized if the word was. All capitals never
/// come here, as [scanWords] skips them.
String inShapeOf(String word, String fix) =>
    fix.isEmpty || !_capital.hasMatch(word[0]) ? fix : capital(fix);

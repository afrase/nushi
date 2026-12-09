import 'dart:convert';

/// What the caret is at in settings.json's text, as VS Code's JSON
/// completion reads it (`jsonCompletion.ts`: the node at the caret, the
/// word before it, the separator after it, whether it's in a comment):
/// the place to complete a key or a value at, read tolerantly, since the
/// text is broken while it's typed.
enum JsonPlace {
  /// A property's name: inside its string, a bare word, or where one
  /// goes (after `{`, a comma, or a value with its comma still missing).
  key,

  /// A property's value: after its colon, or inside its string, number
  /// or word.
  value,

  /// Nothing to complete: a comment, a key's colon still to come,
  /// outside the top object, nothing typed yet.
  none,
}

/// The caret's place in a JSON-with-comments text ([jsonSpotAt]).
final class JsonSpot {
  const new({
    required this.place,
    required this.start,
    required this.end,
    required this.typed,
    this.key = '',
    this.keys = const {},
    this.top = false,
    this.inComment = false,
    this.inString = false,
    this.hasValue = false,
    this.commaAfter = false,
  });

  /// Nothing to complete at [at].
  const new none(int at, {this.inComment = false})
    : place = JsonPlace.none,
      start = at,
      end = at,
      typed = '',
      key = '',
      keys = const {},
      top = false,
      inString = false,
      hasValue = false,
      commaAfter = false;

  final JsonPlace place;

  /// What an accepted completion replaces: the whole token the caret is
  /// in (a string with both its quotes, closed or not), else nothing at
  /// the caret.
  final int start;
  final int end;

  /// The text from [start] to the caret: what the list filters by,
  /// starting at a string's opening quote, as VS Code's does.
  final String typed;

  /// At a value, the key it belongs to; at a key, the key as typed so far
  /// (without its quotes).
  final String key;

  /// The other keys of the object the caret is in.
  final Set<String> keys;

  /// Whether that object is the file's top object, where the settings are.
  final bool top;

  /// The caret is in a `//` or `/* */` comment.
  final bool inComment;

  /// The caret is in a string (a key's or a value's).
  final bool inString;

  /// At a key: a colon follows it, so a value is there already.
  final bool hasValue;

  /// Whatever is inserted needs a comma after it: the next thing is
  /// neither a comma, `}`, `]` nor the end of the text.
  final bool commaAfter;
}

enum _T {
  open,
  close,
  openList,
  closeList,
  colon,
  comma,
  string,
  word,
  comment,
}

typedef _Token = ({_T kind, int start, int end});

/// The tokens of [text], tolerantly: a string ends at its closing quote,
/// or unclosed at the line's end; a comment unclosed at the text's end;
/// anything else that isn't punctuation or space is a word.
List<_Token> _tokens(String text) {
  final out = <_Token>[];
  var i = 0;
  final n = text.length;
  while (i < n) {
    final c = text.codeUnitAt(i);
    final next = i + 1 < n ? text.codeUnitAt(i + 1) : -1;
    if (c == 0x20 || c == 0x09 || c == 0x0a || c == 0x0d) {
      i++;
    } else if (c == 0x2f && next == 0x2f) {
      final end = text.indexOf('\n', i);
      out.add((kind: _T.comment, start: i, end: end < 0 ? n : end));
      i = end < 0 ? n : end;
    } else if (c == 0x2f && next == 0x2a) {
      final end = text.indexOf('*/', i + 2);
      final stop = end < 0 ? n : end + 2;
      out.add((kind: _T.comment, start: i, end: stop));
      i = stop;
    } else if (c == 0x22) {
      var j = i + 1;
      while (j < n) {
        final d = text.codeUnitAt(j);
        if (d == 0x5c) {
          j += 2;
          continue;
        }
        if (d == 0x22) {
          j++;
          break;
        }
        if (d == 0x0a || d == 0x0d) break;
        j++;
      }
      final stop = j > n ? n : j;
      out.add((kind: _T.string, start: i, end: stop));
      i = stop;
    } else if (_punct[c] case final kind?) {
      out.add((kind: kind, start: i, end: i + 1));
      i++;
    } else {
      var j = i + 1;
      while (j < n && !_endsWord(text, j)) {
        j++;
      }
      out.add((kind: _T.word, start: i, end: j));
      i = j;
    }
  }
  return out;
}

const Map<int, _T> _punct = {
  0x7b: _T.open,
  0x7d: _T.close,
  0x5b: _T.openList,
  0x5d: _T.closeList,
  0x3a: _T.colon,
  0x2c: _T.comma,
};

bool _endsWord(String text, int i) {
  final c = text.codeUnitAt(i);
  if (c == 0x20 || c == 0x09 || c == 0x0a || c == 0x0d || c == 0x22) {
    return true;
  }
  if (_punct.containsKey(c)) return true;
  final next = i + 1 < text.length ? text.codeUnitAt(i + 1) : -1;
  return c == 0x2f && (next == 0x2f || next == 0x2a);
}

/// An object or a list being read, and where in it the reading is.
final class _Frame {
  new({required this.object});

  final bool object;
  _S state = _S.expectKey;
  String key = '';
  final Set<String> keys = {};
}

enum _S { expectKey, afterKey, expectValue, afterValue }

/// A key's text without its quotes, as JSON reads it where it can.
String _unquote(String raw) {
  if (raw.length >= 2 && raw.endsWith('"')) {
    try {
      final v = jsonDecode(raw);
      if (v is String) return v;
    } on FormatException {
      // Kept as written below.
    }
  }
  final body = raw.startsWith('"') ? raw.substring(1) : raw;
  return body.endsWith('"') ? body.substring(0, body.length - 1) : body;
}

/// Where [caret] is in [text] (offsets in UTF-16 units, lines broken by
/// `\n`): a key or a value of which key, the token an accepted
/// completion replaces, the object's other keys, and whether a comma
/// must follow. Correct on broken text: an unclosed string, a missing
/// comma or colon, an object not closed yet.
JsonSpot jsonSpotAt(String text, int caret) {
  final tokens = _tokens(text);
  // The token holding the caret: a comment or a string from after its
  // start to its end (a string's closing quote counts, its opening one
  // not: before it is outside it), a word from its start to its end.
  var at = -1;
  for (final (i, t) in tokens.indexed) {
    if (t.start > caret) break;
    if (t.kind == _T.comment) {
      final unclosed =
          text.startsWith('/*', t.start) && !text.startsWith('*/', t.end - 2);
      final lineComment = text.startsWith('//', t.start);
      if (caret > t.start &&
          (caret < t.end || (caret == t.end && (lineComment || unclosed)))) {
        return JsonSpot.none(caret, inComment: true);
      }
    } else if (t.kind == _T.word && caret <= t.end ||
        t.kind == _T.string && caret > t.start && caret <= t.end) {
      at = i;
      break;
    }
  }
  final start = at < 0 ? caret : tokens[at].start;
  final end = at < 0 ? caret : tokens[at].end;

  final stack = <_Frame>[];
  _Frame? frame;
  var state = _S.expectKey;
  var key = '';
  var top = false;
  var snapped = false;
  var after = -1; // the first token after the replaced range
  for (final (i, t) in tokens.indexed) {
    if (!snapped && (i == at || (at < 0 && t.start >= caret))) {
      snapped = true;
      frame = stack.isEmpty ? null : stack.last;
      state = frame?.state ?? _S.expectKey;
      key = frame?.key ?? '';
      top = stack.length == 1;
    }
    if (snapped && after < 0 && t.start >= end && t.kind != _T.comment) {
      after = i;
    }
    if (snapped && frame != null && !stack.contains(frame)) break;
    _step(stack, t, text, own: i == at);
  }
  if (!snapped) {
    frame = stack.isEmpty ? null : stack.last;
    state = frame?.state ?? _S.expectKey;
    key = frame?.key ?? '';
    top = stack.length == 1;
  }
  final f = frame;
  if (f == null || !f.object) return JsonSpot.none(caret);
  final next = after < 0 ? null : tokens[after].kind;
  final commaAfter =
      next != null &&
      next != _T.comma &&
      next != _T.close &&
      next != _T.closeList;
  final inString = at >= 0 && tokens[at].kind == _T.string;
  final typed = text.substring(start, caret);
  switch (state) {
    case _S.expectKey || _S.afterValue:
      final own = at < 0 ? '' : _unquote(text.substring(start, end));
      return JsonSpot(
        place: JsonPlace.key,
        start: start,
        end: end,
        typed: typed,
        key: own,
        keys: f.keys,
        top: top,
        inString: inString,
        hasValue: next == _T.colon,
        commaAfter: commaAfter,
      );
    case _S.expectValue:
      return JsonSpot(
        place: JsonPlace.value,
        start: start,
        end: end,
        typed: typed,
        key: key,
        keys: f.keys,
        top: top,
        inString: inString,
        commaAfter: commaAfter,
      );
    case _S.afterKey:
      return JsonSpot.none(caret);
  }
}

/// Reads [t] into [stack]. The caret's own token ([own]) moves the state
/// on but isn't one of the object's keys.
void _step(List<_Frame> stack, _Token t, String text, {required bool own}) {
  final top = stack.isEmpty ? null : stack.last;
  switch (t.kind) {
    case _T.comment:
      return;
    case _T.open || _T.openList:
      top?.state = _S.afterValue;
      stack.add(_Frame(object: t.kind == _T.open));
    case _T.close || _T.closeList:
      final object = t.kind == _T.close;
      while (stack.isNotEmpty) {
        if (stack.removeLast().object == object) break;
      }
    case _T.colon:
      if (top != null && top.object && top.state == _S.afterKey) {
        top.state = _S.expectValue;
      }
    case _T.comma:
      top?.state = top.object ? _S.expectKey : _S.expectValue;
    case _T.string || _T.word:
      if (top == null) return;
      if (top.object && top.state != _S.expectValue) {
        top
          ..key = _unquote(text.substring(t.start, t.end))
          ..state = _S.afterKey;
        if (!own) top.keys.add(top.key);
      } else {
        top.state = _S.afterValue;
      }
  }
}

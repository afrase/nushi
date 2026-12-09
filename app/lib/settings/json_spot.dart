import 'dart:collection';
import 'dart:convert';

import 'package:nushi/settings/json_tokens.dart';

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
  /// in (a string with both its quotes; an unclosed one up to the caret
  /// and the name's letters after it), else nothing at the caret.
  final int start;
  final int end;

  /// The text from [start] to the caret: what the list filters by,
  /// starting at a string's opening quote, as VS Code's does.
  final String typed;

  /// At a value, the key it belongs to; at a key, the key as typed so far
  /// (without its quotes).
  final String key;

  /// The other keys of the object the caret is in; empty when read
  /// without them ([JsonReader.spotAt]).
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

  /// This spot with [keys] as the object's other keys.
  JsonSpot withKeys(Set<String> keys) => place == JsonPlace.none
      ? this
      : JsonSpot(
          place: place,
          start: start,
          end: end,
          typed: typed,
          key: key,
          keys: keys,
          top: top,
          inString: inString,
          hasValue: hasValue,
          commaAfter: commaAfter,
        );
}

/// An object or a list being read, and where in it the reading is.
final class _Frame {
  new({required this.object});

  final bool object;
  _S state = _S.expectKey;
  String key = '';

  /// Where the last key read ends.
  int keyEnd = -1;
  final Set<String> keys = {};

  /// This frame's place without its keys: what a kept reading holds.
  _Frame copy() => _Frame(object: object)
    ..state = state
    ..key = key
    ..keyEnd = keyEnd;
}

enum _S { expectKey, afterKey, expectValue, afterValue }

/// A reading kept to start from again: the open objects and lists after
/// the tokens that end by `at`, good while nothing before `safe` has
/// changed (the start of the line the caret was on, or just past what
/// decided the last token's end).
typedef _Mark = ({int at, int safe, List<_Frame> stack});

/// A kept place at [at], on the caret's [line] or before it. Before the
/// line only space lies between [at] and the line's start, so the line's
/// start is safe; else what decided the last token's end reaches the
/// unit after it (a `/` ending a word is one only before `/` or `*`).
_Mark _markOf(int at, int line, List<_Frame> stack) => (
  at: at,
  safe: at < line ? line : at + 2,
  stack: [for (final f in stack) f.copy()],
);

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

/// Where [caret] is in [text], its object's other keys too, read once
/// from the text's start.
JsonSpot jsonSpotAt(String text, int caret) =>
    JsonReader().spotAt(JsonText.of(text), caret, keys: true);

/// Reads where the caret is in a JSON-with-comments text, keeping how
/// the reading stood at the start of the caret's line and every
/// [every] tokens: the next read starts at the last kept place before
/// the caret while nothing before it has changed ([edited]). Typing on a
/// line reads that line's tokens and one past them, a jump at most
/// [every] more, not the file. The object's other keys need the whole
/// object, so they are read only when asked for.
final class JsonReader {
  new({this.every = keptEvery});

  /// How many tokens apart the kept places are at most.
  final int every;
  static const keptEvery = 4096;

  /// The kept places by `at`; their `safe` grows with it.
  final _marks = SplayTreeMap<int, _Mark>();

  /// The text changed from [from] on: the kept places past it go.
  void edited(int from) {
    for (var k = _marks.lastKey(); k != null; k = _marks.lastKey()) {
      if (_marks[k]!.safe <= from) return;
      _marks.remove(k);
    }
  }

  /// The last kept place a read up to [caret] can start at.
  _Mark? _before(int caret) {
    for (var k = _marks.lastKeyBefore(caret); k != null;) {
      final m = _marks[k]!;
      if (m.safe <= caret) return m;
      k = _marks.lastKeyBefore(k);
    }
    return null;
  }

  /// Where [caret] is in [text]: a key or a value of which key, the token
  /// an accepted completion replaces, whether a comma must follow, and
  /// with [keys] the object's other keys (read from the text's start to
  /// the object's end). Correct on broken text: an unclosed string, a
  /// missing comma or colon, an object not closed yet.
  JsonSpot spotAt(JsonText text, int caret, {bool keys = false}) {
    final line = text.lineStart(caret);
    final m = keys ? null : _before(caret);
    final stack = [for (final f in m?.stack ?? const <_Frame>[]) f.copy()];
    final lexer = JsonLexer(text, m?.at ?? 0, caret: caret);
    var last = lexer.pos;
    var lineKept = false;
    var count = 0;

    // The token holding the caret: a comment or a string from after its
    // start to its end (a string's closing quote counts, its opening one
    // not: before it is outside it), a word from its start to its end.
    JsonToken? own;
    var snapped = false;
    _Frame? frame;
    var state = _S.expectKey;
    var key = '';
    var keyEnd = -1;
    var top = false;
    var end = caret;
    JsonToken? after; // the first token after the replaced range
    void snap() {
      snapped = true;
      frame = stack.isEmpty ? null : stack.last;
      state = frame?.state ?? _S.expectKey;
      key = frame?.key ?? '';
      keyEnd = frame?.keyEnd ?? -1;
      top = stack.length == 1;
      end = own?.end ?? caret;
    }

    for (var t = lexer.next(); t != null; t = lexer.next()) {
      // Only before the caret's line: what comes after it is read as
      // this caret has it (an unclosed string holding it ends there).
      if (!lineKept && t.end >= line) {
        lineKept = true;
        _marks[last] = _markOf(last, line, stack);
      } else if (!lineKept && ++count % every == 0) {
        _marks[last] = _markOf(last, last, stack);
      }
      if (!snapped) {
        if (t.kind == JsonTokenKind.comment) {
          if (caret > t.start && (caret < t.end || caret == t.end && t.open)) {
            return JsonSpot.none(caret, inComment: true);
          }
        } else if (t.start <= caret &&
            caret <= t.end &&
            (t.kind == JsonTokenKind.word ||
                t.kind == JsonTokenKind.string && caret > t.start)) {
          own = t;
          snap();
        }
        if (!snapped && t.start >= caret) snap();
      }
      if (snapped &&
          after == null &&
          t.start >= end &&
          t.kind != JsonTokenKind.comment) {
        after = t;
      }
      if (snapped && !keys && after != null) break;
      if (snapped && frame != null && !stack.contains(frame)) break;
      _step(stack, t, text, own: t.start == own?.start, keys: keys);
      last = t.end;
    }
    if (!lineKept) _marks[last] = _markOf(last, line, stack);
    if (!snapped) snap();
    final f = frame;
    if (f == null || !f.object) return JsonSpot.none(caret);
    final next = after?.kind;
    final commaAfter =
        next != null &&
        next != JsonTokenKind.comma &&
        next != JsonTokenKind.close &&
        next != JsonTokenKind.closeList;
    final start = own?.start ?? caret;
    final inString = own?.kind == JsonTokenKind.string;
    final typed = text.slice(start, caret);
    // A string on a later line than a key still waiting for its colon
    // starts a property of its own, as VS Code's parser reads it.
    if (state == _S.afterKey && text.lineStart(start) > keyEnd) {
      state = _S.expectKey;
    }
    switch (state) {
      case _S.expectKey || _S.afterValue:
        return JsonSpot(
          place: JsonPlace.key,
          start: start,
          end: end,
          typed: typed,
          key: own == null ? '' : _unquote(text.slice(start, end)),
          keys: f.keys,
          top: top,
          inString: inString,
          hasValue: next == JsonTokenKind.colon,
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
}

/// Reads [t] into [stack]. The caret's own token ([own]) moves the state
/// on but isn't one of the object's keys; [keys]: the keys are kept.
void _step(
  List<_Frame> stack,
  JsonToken t,
  JsonText text, {
  required bool own,
  required bool keys,
}) {
  final top = stack.isEmpty ? null : stack.last;
  switch (t.kind) {
    case JsonTokenKind.comment:
      return;
    case JsonTokenKind.open || JsonTokenKind.openList:
      top?.state = _S.afterValue;
      stack.add(_Frame(object: t.kind == JsonTokenKind.open));
    case JsonTokenKind.close || JsonTokenKind.closeList:
      final object = t.kind == JsonTokenKind.close;
      while (stack.isNotEmpty) {
        if (stack.removeLast().object == object) break;
      }
    case JsonTokenKind.colon:
      if (top != null && top.object && top.state == _S.afterKey) {
        top.state = _S.expectValue;
      }
    case JsonTokenKind.comma:
      top?.state = top.object ? _S.expectKey : _S.expectValue;
    case JsonTokenKind.string || JsonTokenKind.word:
      if (top == null) return;
      if (top.object && top.state != _S.expectValue) {
        top
          ..key = own ? '' : _unquote(text.slice(t.start, t.end))
          ..keyEnd = t.end
          ..state = _S.afterKey;
        if (keys && !own) top.keys.add(top.key);
      } else {
        top.state = _S.afterValue;
      }
  }
}

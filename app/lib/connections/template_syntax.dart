import 'package:nushi/composer/composer_code.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart' show DeshiTemplateField;
import 'package:nushi/spelling/spell_check.dart';
import 'package:nushi/theme/theme.dart';

/// The existing prose editor, with one more paint layer. Keep actions out
/// of spell check, and don't let Markdown hide Go quotes or comment markers.
class PromptText extends ComposerText {
  new({required this.system});

  final bool system;
  List<DeshiTemplateField> fields = const [];
  TemplateSyntax? _syntax;

  TemplateSyntax get syntax {
    if (_syntax?.text != text) _syntax = TemplateSyntax(text, system: system);
    return _syntax!;
  }

  @override
  List<MarkSpan> get code => fields.isEmpty
      ? super.code
      : ([...super.code, ...syntax.actions]..sort((a, b) => a.start - b.start));

  @override
  List<MarkSpan> get markdown {
    if (fields.isEmpty || syntax.actions.isEmpty) return super.markdown;
    final actions = syntax.actions;
    var i = 0;
    return super.markdown.where((m) {
      while (i < actions.length && actions[i].end <= m.start) {
        i++;
      }
      return i == actions.length || m.start < actions[i].start;
    }).toList();
  }

  @override
  List<SpanPaint> extraPaints(BuildContext context) => fields.isEmpty
      ? const []
      : syntax.paint(NushiTheme.of(context).t, {
          for (final f in fields) f.name,
        }, caret: selection.extentOffset);
}

/// Only lex enough to colour an unfinished action and find a word at the
/// caret. Deshi's Go parser is the authority on valid syntax and fields.
class TemplateSyntax {
  new(this.text, {required bool system}) {
    var from = 0;
    for (final m in _opening.allMatches(text)) {
      if (m.start < from) continue;
      if (!m[0]!.startsWith('{{')) {
        if (system) _tokens.add((m.start, m.end, Capture.field));
        continue;
      }
      from = _scan(m.start, m.end);
      actions.add((
        start: m.start,
        end: from,
        kind: MarkKind.code,
        open: 0,
        close: 0,
      ));
    }
  }

  final String text;
  final actions = <MarkSpan>[];
  final _tokens = <(int, int, Capture)>[];
  final _inside = <({int start, int end, bool closed})>[];
  final _quoted = <TextRange>[];

  static final _opening = RegExp(
    r'\{\{(?:-(?=\s))?|\{(?:folder|date|system)\}',
  );
  static final _token = RegExp(
    r'''-?\}\}|/\*|["'`]|\.[a-zA-Z_][\w]*|\$\w*|\w+|\s+|.''',
    dotAll: true,
  );

  int _scan(int open, int start) {
    _tokens.add((open, start, Capture.declaration));
    var at = start;
    while (at < text.length) {
      // While typing before another action, its }} belongs to it.
      if (text.startsWith('{{', at)) break;
      final token = _token.matchAsPrefix(text, at)![0]!;
      var end = at + token.length;
      if (token.endsWith('}}')) {
        _inside.add((start: start, end: at, closed: true));
        _tokens.add((at, end, Capture.declaration));
        return end;
      }
      final kind = switch (token) {
        '/*' => Capture.comment,
        '"' || "'" || '`' => Capture.string,
        'if' || 'else' || 'end' || 'with' => Capture.keyword,
        'true' || 'false' || 'nil' => Capture.constant,
        _ when token.startsWith('.') || token.startsWith(r'$') => Capture.field,
        _ when _number.hasMatch(token) => Capture.number,
        _ when token.trim().isNotEmpty => Capture.symbol,
        _ => null,
      };
      if (kind == Capture.comment || kind == Capture.string) {
        // Neither braces nor dots inside these are template syntax.
        final stop = token == '/*' ? '*/' : token;
        while (end < text.length && !text.startsWith(stop, end)) {
          if (text[end] == r'\' &&
              (stop == '"' || stop == "'") &&
              end + 1 < text.length) {
            end++;
          }
          end++;
        }
        final closed = end < text.length;
        if (closed) end += stop.length;
        _quoted.add(TextRange(start: at, end: closed ? end : end + 1));
      }
      if (kind != null) _tokens.add((at, end, kind));
      at = end;
    }
    _inside.add((start: start, end: at, closed: false));
    return at;
  }

  static final _number = RegExp(r'^\d');
  static final _word = RegExp(r'(?:^|[\s(|]|\$)(\.?\w*)$');
  static final _tail = RegExp(r'\w*');
  static final _close = RegExp(r'[ \t]*-?\}\}');

  /// A manual request in prose wraps the pick in braces. Within an action
  /// replace the whole word, including any part after the caret.
  TemplateSpot? spot(TextSelection selection, {required bool manual}) {
    if (!selection.isValid || selection.end > text.length) return null;
    if (!manual && !selection.isCollapsed) return null;
    final at = selection.start;
    for (final action in _inside) {
      if (at < action.start) break;
      if (at > action.end) continue;
      if (selection.end > action.end ||
          _quoted.any((q) => at > q.start && at < q.end)) {
        return null;
      }
      final prefix = text.substring(action.start, at);
      final query = _word.firstMatch(prefix)?[1];
      if (query == null) return null;
      final start = at - query.length;
      final full = text.substring(action.start, start).trim().isEmpty;
      if (!manual && query.isEmpty && !full) return null;
      var end = _tail.matchAsPrefix(text, selection.end)!.end;
      var suffix = action.closed ? '' : '}}';
      // Take the caret past an existing closing pair for a complete action.
      final match = _close.matchAsPrefix(text, end);
      if (full && action.closed && match != null) {
        suffix = match[0]!;
        end = match.end;
      }
      return TemplateSpot(start, end, query, full: full, suffix: suffix);
    }
    return manual
        ? TemplateSpot(
            at,
            selection.end,
            '',
            full: true,
            prefix: '{{',
            suffix: '}}',
          )
        : null;
  }

  List<SpanPaint> paint(Tokens t, Set<String> names, {int? caret}) {
    final colours = <Capture, TextStyle>{};
    final unknown = TextStyle(
      color: t.crashed,
      decoration: TextDecoration.underline,
      decorationStyle: TextDecorationStyle.wavy,
      decorationColor: t.crashed,
    );
    final out = <SpanPaint>[];
    for (final (start, end, kind) in _tokens) {
      final field =
          kind == Capture.field && text[start] == '.' && end > start + 1;
      final name = field ? text.substring(start + 1, end) : '';
      final bad =
          field &&
          !names.contains(name) &&
          (end != caret ||
              !names.any(
                (n) => n.toLowerCase().startsWith(name.toLowerCase()),
              ));
      final style = colours[kind] ??= TextStyle(
        color: t.syntax[kind]?.color ?? t.text,
      );
      out.add((start, end, bad ? unknown : style));
    }
    return out;
  }
}

/// [prefix] and [suffix] supply just the delimiters that are needed.
class TemplateSpot {
  const new(
    this.start,
    this.end,
    this.query, {
    required this.full,
    required this.suffix,
    this.prefix = '',
  });
  final int start;
  final int end;
  final String query;
  final bool full;
  final String prefix;
  final String suffix;
}

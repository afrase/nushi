import 'dart:convert';

import 'package:nushi/gen/nushi/v1/nushi.pb.dart';

// Match commands, not words in arguments: searching for how a PR is opened
// can print example PR addresses. Keep in step with pull_commands.go and
// the fixtures in internal/features/chats/testdata/pull_calls.json.
const _start =
    r'^[ \t]*(?:(?:env|command|[a-z_][a-z0-9_]*=\S*)[ \t]+)*(?:/[^ \t\n]*/)?';
final _push = RegExp(
  _start + r'git(?:[ \t]+(?:-c[ \t]+[^-\s]\S*|-\S+))*[ \t]+push(?:\s|$)',
  multiLine: true,
);
final _create = RegExp(
  _start + r'gh[ \t]+pr[ \t]+create(?:\s|$)',
  multiLine: true,
);
final _merge = RegExp(
  _start + r'gh[ \t]+pr[ \t]+merge(?:[ \t]+#?(\d+)|\s|$)',
  multiLine: true,
);
final _tool = RegExp(
  r'^(?:[a-z0-9_.-]+(?:_|\.))?(create_pull_request|merge_pull_request)$',
);
final _shell = RegExp('^(?:/[^ ]*/)?(?:bash|zsh|sh|fish) -[a-z]*c ');

/// Whether the call pushed, including Git options before the verb.
bool pushesBranch(String what) => _push.hasMatch(what);

/// Whether the daemon links the pull request in the result of this call.
bool opensPull(String what) => pullCreateCount(what) > 0;

/// One result per create command, up to the daemon's model.MaxPulls.
int pullCreateCount(String what) => what == 'create_pull_request'
    ? 1
    : _create.allMatches(what).take(10).length;

/// The merge command, with a pull request number in group 1 if supplied.
RegExpMatch? mergeCommand(String what) => _merge.firstMatch(what);

/// Read only the named MCP tool or shell script. A command's title can
/// be just its first line. A JSON newline before gh looks like the letter
/// n until decoded; descriptions and search patterns aren't commands.
String pullCallText(Item it) {
  if (it.mcpTool.isNotEmpty) return it.mcpTool.toLowerCase();
  if (!const {'', 'execute', 'other'}.contains(it.toolKind)) return '';
  final input = _input(it.input);
  for (final tool in [it.tool, it.title, input['tool'], input['name']]) {
    if (tool is String) {
      final name = _tool.firstMatch(tool.toLowerCase())?[1];
      if (name != null) return name;
    }
  }
  for (final key in ['command', 'cmd', 'CommandLine']) {
    if (input.containsKey(key)) return _commandLines(_commandInput(input[key]));
  }
  if (it.toolKind.isNotEmpty && it.toolKind != 'execute') return '';
  final title = it.title.isEmpty ? it.tool : it.title;
  return _commandLines(title.replaceFirst(RegExp(r'^\$ '), ''));
}

Map<String, Object?> _input(String raw) {
  if (raw.isNotEmpty) {
    try {
      if (jsonDecode(raw) case final Map<String, Object?> input) return input;
    } on FormatException {
      // A long input may have been cut. Fall back to the title.
    }
  }
  return const {};
}

/// A script or argv. In argv only a shell's -c argument is a script.
String _commandInput(Object? raw) {
  if (raw is String) {
    final prefix = _shell.firstMatch(raw);
    if (prefix == null) return raw;
    final script = raw.substring(prefix.end);
    if (script.length >= 2 &&
        (script[0] == "'" || script[0] == '"') &&
        script.endsWith(script[0])) {
      return script.substring(1, script.length - 1);
    }
    return raw;
  }
  if (raw is! List<Object?> || raw.any((a) => a is! String)) return '';
  final args = raw.cast<String>();
  if (args.length >= 3 && _shell.hasMatch('${args[0]} ${args[1]} ')) {
    return args[2];
  }
  final special = RegExp(r'[ \t\n;|&()]');
  return [
    for (final a in args)
      if (special.hasMatch(a)) '_' else a,
  ].join(' ');
}

// Mask quoted arguments before splitting at command separators. Consume
// here-documents up to their delimiter lines, not the command after them.
final _part = RegExp(
  r"""'[^']*(?:'|$)|"""
  r'''"(?:[^"\\]|\\.)*(?:"|$)|\\.|'''
  r'''(#[0-9]*)[^\n]*|<<<|<<-?[ \t]*['"]?([\w.-]+)['"]?|[;|&()\n]''',
  dotAll: true,
);

String _commandLines(String script) {
  final lines = StringBuffer();
  final bodies = <String>[];
  var start = 0;
  while (true) {
    final m = _part.allMatches(script, start).firstOrNull;
    if (m == null) {
      lines.write(script.substring(start));
      return lines.toString().toLowerCase();
    }
    lines.write(script.substring(start, m.start));
    if (m[2] case final end?) bodies.add(end);
    start = m.end;
    switch (m[0]) {
      case '\n':
        for (final end in bodies) {
          start = _afterBody(script, start, end);
        }
        bodies.clear();
        lines.writeln();
      case ';' || '|' || '&' || '(' || ')':
        lines.writeln();
      case '\\\n': // line continuation
        break;
      default:
        lines.write(m[1] ?? '_');
    }
  }
}

int _afterBody(String script, int start, String end) {
  var at = start;
  while (at < script.length) {
    final nl = script.indexOf('\n', at);
    if (nl < 0) return script.length;
    if (script.substring(at, nl).replaceFirst(RegExp(r'^\t+'), '') == end) {
      return nl + 1;
    }
    at = nl + 1;
  }
  return at;
}

import 'package:nushi/completion/completion_controller.dart';
import 'package:nushi/completion/text_field_completions.dart';
import 'package:nushi/connections/template_syntax.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart' show DeshiTemplateField;

/// A field from the running daemon or an editable Go template snippet.
class TemplateChoice extends CompletionChoice {
  new field(DeshiTemplateField field, {required bool plain})
    : body = '.${field.name}',
      select = '',
      super(
        label: '.${field.name}',
        description: field.description,
        detail: plain ? field.plain : field.git,
        kind: CompletionKind.field,
      );

  const new snippet(
    String label,
    this.body,
    String description, [
    this.select = '',
  ]) : super(
         label: label,
         description: description,
         detail: 'Snippet',
         kind: CompletionKind.snippet,
       );

  final String body;
  final String select;
}

// The surrounding action supplies the first {{ and the last }}.
const _snippets = [
  TemplateChoice.snippet(
    'if',
    'if .InGit}}\nCheck for changes.\n{{end',
    'Include text only when the condition is true.',
    '.InGit',
  ),
  TemplateChoice.snippet(
    'if … else',
    'if .InGit}}\nCheck the repository.\n{{else}}\n'
        'Work in the current folder.\n{{end',
    'Choose between two instructions.',
    '.InGit',
  ),
  TemplateChoice.snippet(
    'if eq',
    'if eq .OS "darwin"}}\nUse native macOS tools.\n{{end',
    'Include instructions when two values match.',
    '.OS',
  ),
  TemplateChoice.snippet(
    'with',
    'with .ProjectName}}Working on {{.}}.{{end',
    'Use a value as the dot inside this block.',
    '.ProjectName',
  ),
  TemplateChoice.snippet(
    'else',
    'else',
    'Start the alternative branch of a condition.',
  ),
  TemplateChoice.snippet('end', 'end', 'Close the current if or with block.'),
  TemplateChoice.snippet(
    'printf',
    'printf "%s" .ProjectName',
    'Format a field with a Go format string.',
    '%s',
  ),
  TemplateChoice.snippet(
    'eq',
    'eq .OS "darwin"',
    'Compare two values for equality.',
    '.OS',
  ),
  TemplateChoice.snippet(
    'ne',
    'ne .OS "linux"',
    'True when two values differ.',
    '.OS',
  ),
];

class TemplateCompletions extends TextFieldCompletions<TemplateChoice> {
  new(this.text, super.focus) {
    _previous = text.value;
    text.addListener(_changed);
  }

  @override
  final PromptText text;
  bool plain = false;
  late TextEditingValue _previous;
  TemplateSpot? _spot;
  bool _inserting = false;

  @override
  int get shownRows => 7;

  @override
  bool get enabled => super.enabled && text.fields.isNotEmpty;

  void _changed() {
    final old = _previous;
    _previous = text.value;
    if (_inserting || old == _previous) return;
    if (!enabled || old.text == text.text) {
      close();
      return;
    }
    _suggest(manual: false);
  }

  @override
  void openHere() => _suggest(manual: true);

  bool openFields() => _suggest(manual: true, fieldsOnly: true);

  bool _suggest({required bool manual, bool fieldsOnly = false}) {
    if (!enabled) return false;
    final spot = text.syntax.spot(text.selection, manual: manual);
    if (spot == null) {
      close();
      return false;
    }
    final query = spot.query.toLowerCase();
    final choices = [
      for (final field in text.fields)
        TemplateChoice.field(field, plain: plain),
      if (!fieldsOnly && !query.startsWith('.'))
        for (final snippet in _snippets)
          if (spot.full || const {'eq', 'ne', 'printf'}.contains(snippet.label))
            snippet,
    ];
    final rows = <CompletionMatch<TemplateChoice>>[];
    for (final c in choices) {
      final from = c.kind == CompletionKind.field && !query.startsWith('.')
          ? 1
          : 0;
      if (!c.label.toLowerCase().startsWith(query, from)) continue;
      rows.add((choice: c, at: List.generate(query.length, (i) => i + from)));
    }
    if (rows.isEmpty) {
      close();
      return false;
    }
    final restart = _spot?.start != spot.start;
    _spot = spot;
    present(rows, restart: restart);
    return true;
  }

  @override
  void accept([int? index]) {
    if (!isOpen || !enabled) return;
    final spot = _spot!;
    final choice = shown[index ?? picked].choice;
    final insert = '${spot.prefix}${choice.body}${spot.suffix}';
    final offset =
        spot.start +
        (choice.select.isEmpty ? insert.length : insert.indexOf(choice.select));
    close();
    _inserting = true;
    text.value = TextEditingValue(
      text: text.text.replaceRange(spot.start, spot.end, insert),
      selection: TextSelection(
        baseOffset: offset,
        extentOffset: offset + choice.select.length,
      ),
    );
    _inserting = false;
  }

  @override
  void dispose() {
    text.removeListener(_changed);
    super.dispose();
  }
}

import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/connections/template_syntax.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/theme/theme.dart';

void main() {
  test(
    'colour only template actions, using the theme and exact UTF-16 offsets',
    () {
      const text =
          '🥖 .OS {date} {{- if eq .OS "darwin" -}}yes{{end}} {{.Env}}';
      const t = Tokens.dark;
      Map<String, TextStyle> paints({required bool system}) => {
        for (final (start, end, style) in TemplateSyntax(
          text,
          system: system,
        ).paint(t, {'OS'}))
          text.substring(start, end): style,
      };
      final spans = paints(system: true);
      expect(spans['.OS']!.color, t.syntax[Capture.field]?.color ?? t.text);
      expect(spans['if']!.color, t.syntax[Capture.keyword]?.color ?? t.text);
      expect(
        spans['"darwin"']!.color,
        t.syntax[Capture.string]?.color ?? t.text,
      );
      expect(spans['.Env']!.decorationStyle, TextDecorationStyle.wavy);
      expect(spans.keys, containsAll(['{{-', '-}}', 'eq', '{date}']));
      expect(spans.keys, isNot(contains('yes')));
      expect(paints(system: false).keys, isNot(contains('{date}')));
    },
  );

  TemplateSpot? at(String before, [String after = '']) => TemplateSyntax(
    before + after,
    system: false,
  ).spot(TextSelection.collapsed(offset: before.length), manual: true);

  test(
    'quotes and comments suppress suggestions, including unfinished ones',
    () {
      for (final before in [
        '{{/* }} .Pr',
        r'{{printf "a\" }} .Pr',
        '{{`}} .Pr',
        "{{'a",
        '{{ /* .Pr',
      ]) {
        expect(at(before), isNull, reason: before);
      }
      expect(at('{{/* }} */}} after ')!.prefix, '{{');
      expect(at('{{printf "}}" .Pr')!.query, '.Pr');
      expect(at('{{if eq .OS `darwin`}}{{.Pr')!.query, '.Pr');
    },
  );

  test(
    'picks keep trim markers, existing braces, pipes and following prose',
    () {
      String insert(String before, String after) {
        final spot = at(before, after)!;
        return (before + after).replaceRange(
          spot.start,
          spot.end,
          '${spot.prefix}.ProjectName${spot.suffix}',
        );
      }

      expect(insert('A ', '.'), 'A {{.ProjectName}}.');
      expect(insert('{{- .Pr', 'ojectRoot -}}.'), '{{- .ProjectName -}}.');
      expect(insert('{{if .Pr', '}}.'), '{{if .ProjectName}}.');
      expect(insert('{{.Pr', ' | print}}.'), '{{.ProjectName | print}}.');
      expect(insert('{{.Pr', '.'), '{{.ProjectName}}.');
      expect(insert('{{.Pr', '\n{{end}}'), '{{.ProjectName}}\n{{end}}');
      expect(insert(r'{{$.Pr', '}}'), r'{{$.ProjectName}}');
    },
  );
}

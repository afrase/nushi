import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/settings/settings.dart';
import 'package:nushi/settings/settings_rows.dart';
import 'package:nushi/terminals/terminal_find.dart' show terminalStyle;
import 'package:nushi/theme/theme.dart';

/// Two static samples. Only the type and colors come from the terminal.
class TerminalPreview extends StatefulWidget {
  const new({super.key});

  @override
  State<TerminalPreview> createState() => _TerminalPreviewState();
}

class _TerminalPreviewState extends State<TerminalPreview> {
  bool _characters = false;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    return SettingsGroup(
      children: [
        Padding(
          padding: const EdgeInsets.fromLTRB(14, 9, 10, 9),
          child: Wrap(
            alignment: WrapAlignment.spaceBetween,
            crossAxisAlignment: WrapCrossAlignment.center,
            spacing: 8,
            runSpacing: 8,
            children: [
              Row(
                mainAxisSize: MainAxisSize.min,
                spacing: 8,
                children: [
                  Icon(Icons.terminal, color: t.textSecondary, size: 17),
                  Text(
                    'Preview',
                    style: theme.ui(t.text, weight: FontWeight.w600),
                  ),
                ],
              ),
              Segmented<bool>(
                value: _characters,
                onCard: true,
                segments: const [(false, 'Shell'), (true, 'Characters')],
                onChanged: (value) => setState(() => _characters = value),
              ),
            ],
          ),
        ),
        Container(
          color: t.codeBlock,
          padding: const EdgeInsets.all(18),
          child: ListenableBuilder(
            listenable: Listenable.merge([terminalFont, terminalFontSize]),
            builder: (context, _) {
              // Keep the terminal's actual icon fallback in both samples.
              final font = terminalStyle().toTextStyle(color: t.text);
              return _characters ? _specimen(theme, font) : _shell(theme, font);
            },
          ),
        ),
      ],
    );
  }
}

TextSpan _ink(String text, Color color, {bool bold = false}) => TextSpan(
  text: text,
  style: TextStyle(color: color, fontWeight: bold ? FontWeight.bold : null),
);

// Keep each icon with its filename when a narrow preview wraps.
TextSpan _file(String icon, String name, Color color) => TextSpan(
  children: [
    _ink('$icon\u00a0\u00a0', color),
    TextSpan(text: name),
  ],
);

Widget _shell(NushiTheme theme, TextStyle font) {
  final t = theme.t;
  final a = t.terminal;
  final prompt = TextSpan(
    children: [_ink('~/w/o/', t.textMuted), _ink('src ❯ ', t.text, bold: true)],
  );
  return Text.rich(
    TextSpan(
      children: [
        _ink('~/w/', t.textMuted),
        _ink('orchard ❯ ', t.text, bold: true),
        const TextSpan(text: 'cd '),
        TextSpan(
          text: 'src/',
          style: TextStyle(
            color: a.cyan,
            decoration: TextDecoration.underline,
            decorationColor: a.cyan,
          ),
        ),
        const TextSpan(text: '\n'),
        prompt,
        const TextSpan(text: 'ls\n'),
        _ink(
          '\u{f07c}\u00a0\u00a0assets    \u{f07c}\u00a0\u00a0views    ',
          a.brightBlue,
          bold: true,
        ),
        _file('\u{e628}', 'main.ts    ', a.blue),
        _file('\u{e60b}', 'palette.json    ', a.yellow),
        _file('\u{e749}', 'theme.css\n', a.magenta),
        prompt,
        const TextSpan(text: 'git status '),
        _ink('--short\n', a.cyan),
        _ink('A  ', a.green),
        const TextSpan(text: 'palette.json\n'),
        _ink(' M ', a.red),
        const TextSpan(text: 'theme.css\n'),
        prompt,
        const TextSpan(text: 'git d'),
        TextSpan(
          text: 'i',
          style: TextStyle(color: t.codeBlock, backgroundColor: t.text),
        ),
        _ink('ff -- theme.css', Color.lerp(t.textMuted, t.codeBlock, 0.29)!),
      ],
    ),
    style: font,
    key: const ValueKey('terminal-preview'),
  );
}

Widget _specimen(NushiTheme theme, TextStyle font) {
  final t = theme.t;
  final a = t.terminal;
  Widget row(String label, InlineSpan sample) => Row(
    crossAxisAlignment: CrossAxisAlignment.baseline,
    textBaseline: TextBaseline.alphabetic,
    children: [
      SizedBox(
        width: 108,
        child: Text(label, style: theme.ui(t.textMuted, size: 12)),
      ),
      Expanded(child: Text.rich(sample, style: font)),
    ],
  );
  return Column(
    spacing: 18,
    children: [
      row(
        'Lookalikes',
        const TextSpan(text: '0 O o    1 l I |    2 Z    5 S    8 B    rn m'),
      ),
      row(
        'Punctuation',
        const TextSpan(
          text: r'''() [] {} <>   / \   , . : ;   ' " `   ~ ^ _ -''',
        ),
      ),
      row(
        'Operators',
        const TextSpan(text: '!=  ==  ===  <=  >=  =>  ->  ::  &&  ||  +=  ??'),
      ),
      row(
        'Nerd Font icons',
        TextSpan(
          children: [
            _file('\u{f07b}', 'Folder    ', a.blue),
            _file('\u{f418}', 'Branch    ', a.magenta),
            _file('\u{e65e}', 'Go    ', a.cyan),
            _file('\u{e64c}', 'Dart    ', a.blue),
            _file('\u{f48a}', 'Markdown', a.yellow),
          ],
        ),
      ),
    ],
  );
}

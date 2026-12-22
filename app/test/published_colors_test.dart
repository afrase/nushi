// A named third-party theme draws what it's known by in its published
// colors (ADR 0086): the surfaces, the body text, the selection, code's
// colors, a diff's fills and the terminal's sixteen, each as its source
// has it (docs/development.md's Dependencies names each source and its
// version). These are not held to the contrast floors of `tokens_test`:
// code's colors, the terminal's and a diff's, and the transcript's body
// text are no pair of `contrastWarnings`.
import 'package:flutter/widgets.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/theme/contrast.dart';
import 'package:nushi/theme/theme.dart';
import 'package:nushi/theme/theme_file.dart';

/// [t]'s colors by a theme file's names, and its terminal's own text.
Map<String, Color> _colors(Tokens t) => {
  ...tokenColors(t),
  'terminal.foreground': ?t.terminal.foreground,
};

void _published(String theme, Tokens t, Map<String, int> rgb) {
  final colors = _colors(t);
  for (final MapEntry(key: name, value: hex) in rgb.entries) {
    expect(
      colors[name],
      Color(0xFF000000 | hex),
      reason: '$theme: $name is #${hex.toRadixString(16).padLeft(6, '0')}',
    );
  }
}

void main() {
  test('Tokyo Night is tokyonight.nvim’s Night and Day', () {
    final tokyo = builtInTheme('tokyo-night')!;
    expect(tokyo.darkName, 'Tokyo Night');
    expect(tokyo.lightName, 'Tokyo Night Day');
    // extras/lua/tokyonight_night.lua.
    _published('Night', tokyo.dark, {
      'base': 0x1a1b26, // bg
      'window': 0x16161e, // bg_dark, the side bar's
      'codeBlock': 0x16161e,
      'lifted': 0x292e42, // bg_highlight
      'text': 0xc0caf5, // fg
      'agentText': 0xc0caf5,
      'textSecondary': 0xa9b1d6, // fg_dark
      'accent': 0x7aa2f7, // blue
      'link': 0x7aa2f7,
      'accentSoft': 0x283457, // bg_visual, the selection
      'userBand': 0x283457,
      'needs': 0xe0af68, // yellow
      'done': 0x9ece6a, // green
      'crashed': 0xf7768e, // red
      'syntax.comment': 0x565f89,
      'syntax.keyword': 0xbb9af7, // magenta
      'syntax.declaration': 0x7aa2f7, // blue
      'syntax.type': 0x2ac3de, // blue1
      'syntax.string': 0x9ece6a, // green
      'syntax.number': 0xff9e64, // orange
      'syntax.constant': 0xff9e64,
      'syntax.regexp': 0xb4f9f8, // blue6
      'syntax.field': 0x73daca, // green1
      'syntax.symbol': 0x89ddff, // blue5
      'syntax.parameter': 0xe0af68, // yellow
      'syntax.meta': 0x7dcfff, // cyan
      'syntax.tag': 0xf7768e, // red
      'terminal.black': 0x15161e,
      'terminal.red': 0xf7768e,
      'terminal.green': 0x9ece6a,
      'terminal.yellow': 0xe0af68,
      'terminal.blue': 0x7aa2f7,
      'terminal.magenta': 0xbb9af7,
      'terminal.cyan': 0x7dcfff,
      'terminal.white': 0xa9b1d6,
      'terminal.brightBlack': 0x414868,
      'terminal.brightRed': 0xff899d,
      'terminal.brightGreen': 0x9fe044,
      'terminal.brightYellow': 0xfaba4a,
      'terminal.brightBlue': 0x8db0ff,
      'terminal.brightMagenta': 0xc7a9ff,
      'terminal.brightCyan': 0xa4daff,
      'terminal.brightWhite': 0xc0caf5,
      'diff.background': 0x1a1b26,
      'diff.text': 0xc0caf5,
      'diff.insertedLine': 0x243e4a, // diff.add
      'diff.deletedLine': 0x4a272f, // diff.delete
      'diff.modifiedLine': 0x1f2231, // diff.change
      'diff.modifiedWord': 0x394b70, // diff.text
    });
    // The terminal's text is the theme's, fg.
    expect(tokyo.dark.terminal.foreground, isNull);
    // extras/lua/tokyonight_day.lua.
    _published('Day', tokyo.light, {
      'base': 0xe1e2e7, // bg
      'window': 0xd0d5e3, // bg_dark, the side bar's
      'codeBlock': 0xd0d5e3,
      'selected': 0xc4c8da, // bg_highlight
      'agentText': 0x3760bf, // fg
      'accentSoft': 0xb7c1e3, // bg_visual, the selection
      'userBand': 0xb7c1e3,
      'syntax.comment': 0x848cb5,
      'syntax.keyword': 0x9854f1, // magenta
      'syntax.declaration': 0x2e7de9, // blue
      'syntax.type': 0x188092, // blue1
      'syntax.string': 0x587539, // green
      'syntax.number': 0xb15c00, // orange
      'syntax.constant': 0xb15c00,
      'syntax.regexp': 0x2e5857, // blue6
      'syntax.field': 0x387068, // green1
      'syntax.symbol': 0x006a83, // blue5
      'syntax.parameter': 0x8c6c3e, // yellow
      'syntax.meta': 0x007197, // cyan
      'syntax.tag': 0xf52a65, // red
      'terminal.foreground': 0x3760bf, // fg
      'terminal.black': 0xb4b5b9,
      'terminal.red': 0xf52a65,
      'terminal.green': 0x587539,
      'terminal.yellow': 0x8c6c3e,
      'terminal.blue': 0x2e7de9,
      'terminal.magenta': 0x9854f1,
      'terminal.cyan': 0x007197,
      'terminal.white': 0x6172b0,
      'terminal.brightBlack': 0xa1a6c5,
      'terminal.brightRed': 0xff4774,
      'terminal.brightGreen': 0x5c8524,
      'terminal.brightYellow': 0xa27629,
      'terminal.brightBlue': 0x358aff,
      'terminal.brightMagenta': 0xa463ff,
      'terminal.brightCyan': 0x007ea8,
      'terminal.brightWhite': 0x3760bf,
      'diff.background': 0xe1e2e7,
      'diff.text': 0x3760bf,
      'diff.insertedLine': 0xb7ced5, // diff.add
      'diff.deletedLine': 0xdababe, // diff.delete
      'diff.modifiedLine': 0xd5d9e4, // diff.change
      'diff.modifiedWord': 0x92a6d5, // diff.text
    });
  });

  test('Gruvbox is its Vim scheme’s medium contrast', () {
    final gruvbox = builtInTheme('gruvbox')!;
    // morhetz/gruvbox's colors/gruvbox.vim. A diff's fills are its VS Code
    // port's green and red at 48 of 255, laid twice for a word.
    _published('Gruvbox dark', gruvbox.dark, {
      'base': 0x282828, // dark0
      'window': 0x1d2021, // dark0_hard
      'codeBlock': 0x1d2021,
      'raised': 0x32302f, // dark0_soft
      'lifted': 0x3c3836, // dark1
      'text': 0xebdbb2, // light1
      'agentText': 0xebdbb2,
      'syntax.keyword': 0xfb4934, // bright_red
      'syntax.declaration': 0xb8bb26, // bright_green
      'syntax.type': 0xfabd2f, // bright_yellow
      'syntax.string': 0xb8bb26,
      'syntax.number': 0xd3869b, // bright_purple
      'syntax.regexp': 0x8ec07c, // bright_aqua
      'syntax.constant': 0xd3869b,
      'syntax.field': 0x83a598, // bright_blue
      'syntax.symbol': 0xd3869b,
      'syntax.parameter': 0xebdbb2, // light1
      'syntax.meta': 0x8ec07c,
      'syntax.tag': 0x8ec07c,
      'syntax.comment': 0x928374, // gray
      'syntax.docTag': 0x8ec07c,
      'terminal.black': 0x282828,
      'terminal.red': 0xcc241d,
      'terminal.green': 0x98971a,
      'terminal.yellow': 0xd79921,
      'terminal.blue': 0x458588,
      'terminal.magenta': 0xb16286,
      'terminal.cyan': 0x689d6a,
      'terminal.white': 0xa89984,
      'terminal.brightBlack': 0x928374,
      'terminal.brightRed': 0xfb4934,
      'terminal.brightGreen': 0xb8bb26,
      'terminal.brightYellow': 0xfabd2f,
      'terminal.brightBlue': 0x83a598,
      'terminal.brightMagenta': 0xd3869b,
      'terminal.brightCyan': 0x8ec07c,
      'terminal.brightWhite': 0xebdbb2,
      'diff.background': 0x282828,
      'diff.text': 0xebdbb2,
      'diff.insertedLine': 0x434428,
      'diff.insertedWord': 0x595a28,
      'diff.deletedLine': 0x502e2a,
      'diff.deletedWord': 0x70332c,
    });
    _published('Gruvbox light', gruvbox.light, {
      'base': 0xfbf1c7, // light0
      'window': 0xebdbb2, // light1
      'codeBlock': 0xebdbb2,
      'raised': 0xf2e5bc, // light0_soft
      'text': 0x3c3836, // dark1
      'agentText': 0x3c3836,
      'syntax.keyword': 0x9d0006, // faded_red
      'syntax.declaration': 0x79740e, // faded_green
      'syntax.type': 0xb57614, // faded_yellow
      'syntax.string': 0x79740e,
      'syntax.number': 0x8f3f71, // faded_purple
      'syntax.regexp': 0x427b58, // faded_aqua
      'syntax.constant': 0x8f3f71,
      'syntax.field': 0x076678, // faded_blue
      'syntax.symbol': 0x8f3f71,
      'syntax.parameter': 0x3c3836, // dark1
      'syntax.meta': 0x427b58,
      'syntax.tag': 0x427b58,
      'syntax.comment': 0x928374, // gray
      'syntax.docTag': 0x427b58,
      'terminal.black': 0xfbf1c7,
      'terminal.red': 0xcc241d,
      'terminal.green': 0x98971a,
      'terminal.yellow': 0xd79921,
      'terminal.blue': 0x458588,
      'terminal.magenta': 0xb16286,
      'terminal.cyan': 0x689d6a,
      'terminal.white': 0x7c6f64,
      'terminal.brightBlack': 0x928374,
      'terminal.brightRed': 0x9d0006,
      'terminal.brightGreen': 0x79740e,
      'terminal.brightYellow': 0xb57614,
      'terminal.brightBlue': 0x076678,
      'terminal.brightMagenta': 0x8f3f71,
      'terminal.brightCyan': 0x427b58,
      'terminal.brightWhite': 0x3c3836,
      'diff.background': 0xfbf1c7,
      'diff.text': 0x3c3836,
      'diff.insertedLine': 0xe3d9a4,
      'diff.insertedWord': 0xcfc688,
      'diff.deletedLine': 0xe9c4a3,
      'diff.deletedWord': 0xdb9f85,
    });
    // Visual’s fill: dark3, light3.
    expect(
      gruvbox.dark.diff.textSelection!.withValues(alpha: 1),
      const Color(0xFF665C54),
    );
    expect(
      gruvbox.light.diff.textSelection!.withValues(alpha: 1),
      const Color(0xFFBDAE93),
    );
  });

  test('Dracula is Classic and Alucard', () {
    final dracula = builtInTheme('dracula')!;
    expect(dracula.darkName, 'Dracula');
    expect(dracula.lightName, 'Alucard');
    // draculatheme.com/spec; code's groups by dracula/spec, the surfaces
    // and a diff's fills by dracula/cursor.
    _published('Classic', dracula.dark, {
      'base': 0x282a36,
      'window': 0x21222c, // the side bar
      'codeBlock': 0x21222c,
      'raised': 0x343746, // floating elements
      'lifted': 0x424450,
      'text': 0xf8f8f2,
      'accent': 0xc4a1f9,
      'link': 0x8be9fd,
      'agentText': 0xf8f8f2,
      'syntax.keyword': 0xff79c6, // pink
      'syntax.declaration': 0x50fa7b, // green
      'syntax.type': 0x8be9fd, // cyan
      'syntax.string': 0xf1fa8c, // yellow
      'syntax.number': 0xbd93f9, // purple
      'syntax.regexp': 0xff5555, // red
      'syntax.constant': 0xbd93f9,
      'syntax.field': 0xf8f8f2, // foreground
      'syntax.symbol': 0xbd93f9,
      'syntax.parameter': 0xffb86c, // orange
      'syntax.meta': 0x50fa7b,
      'syntax.tag': 0xff79c6,
      'syntax.comment': 0x6272a4,
      'syntax.docTag': 0xff79c6,
      'terminal.black': 0x21222c,
      'terminal.red': 0xff5555,
      'terminal.green': 0x50fa7b,
      'terminal.yellow': 0xf1fa8c,
      'terminal.blue': 0xbd93f9,
      'terminal.magenta': 0xff79c6,
      'terminal.cyan': 0x8be9fd,
      'terminal.white': 0xf8f8f2,
      'terminal.brightBlack': 0x6272a4,
      'terminal.brightRed': 0xff6e6e,
      'terminal.brightGreen': 0x69ff94,
      'terminal.brightYellow': 0xffffa5,
      'terminal.brightBlue': 0xd6acff,
      'terminal.brightMagenta': 0xff92df,
      'terminal.brightCyan': 0xa4ffff,
      'terminal.brightWhite': 0xffffff,
      'diff.background': 0x282a36,
      'diff.text': 0xf8f8f2,
      'diff.insertedLine': 0x2d443f,
      'diff.insertedWord': 0x36724e,
      'diff.deletedLine': 0x432f3a,
      'diff.deletedWord': 0x723941,
    });
    _published('Alucard', dracula.light, {
      'base': 0xfffbeb,
      'window': 0xdedccf, // the activity bar
      'codeBlock': 0xdedccf,
      'raised': 0xefeddc, // floating elements
      'selected': 0xcfcfde, // the selection
      'text': 0x1f1f1f,
      'accent': 0x644ac9,
      'agentText': 0x1f1f1f,
      'syntax.keyword': 0xa3144d, // pink
      'syntax.declaration': 0x14710a, // green
      'syntax.type': 0x036a96, // cyan
      'syntax.string': 0x846e15, // yellow
      'syntax.number': 0x644ac9, // purple
      'syntax.regexp': 0xcb3a2a, // red
      'syntax.constant': 0x644ac9,
      'syntax.field': 0x1f1f1f, // foreground
      'syntax.symbol': 0x644ac9,
      'syntax.parameter': 0xa34d14, // orange
      'syntax.meta': 0x14710a,
      'syntax.tag': 0xa3144d,
      'syntax.comment': 0x6c664b,
      'syntax.docTag': 0xa3144d,
      'terminal.black': 0xfffbeb,
      'terminal.red': 0xcb3a2a,
      'terminal.green': 0x14710a,
      'terminal.yellow': 0x846e15,
      'terminal.blue': 0x644ac9,
      'terminal.magenta': 0xa3144d,
      'terminal.cyan': 0x036a96,
      'terminal.white': 0x1f1f1f,
      'terminal.brightBlack': 0x6c664b,
      'terminal.brightRed': 0xd74c3d,
      'terminal.brightGreen': 0x198d0c,
      'terminal.brightYellow': 0x9e841a,
      'terminal.brightBlue': 0x7862d0,
      'terminal.brightMagenta': 0xbf185a,
      'terminal.brightCyan': 0x047fb4,
      'terminal.brightWhite': 0x2c2b31,
      'diff.background': 0xfffbeb,
      'diff.text': 0x1f1f1f,
      'diff.insertedLine': 0xe2eacf,
      'diff.insertedWord': 0xaecc9e,
      'diff.deletedLine': 0xf8e3d3,
      'diff.deletedWord': 0xedb9a9,
    });
    // The selection.
    expect(
      dracula.dark.diff.textSelection!.withValues(alpha: 1),
      const Color(0xFF44475A),
    );
    expect(
      dracula.light.diff.textSelection!.withValues(alpha: 1),
      const Color(0xFFCFCFDE),
    );
  });

  test('One Dark is Atom’s One Dark and One Light', () {
    final one = builtInTheme('one-dark')!;
    expect(one.darkName, 'One Dark');
    expect(one.lightName, 'One Light');
    // atom/one-dark-syntax's and atom/one-light-syntax's HSL, as RGB; a
    // diff's fills by atom/github. Atom has no terminal colors: these are
    // its code's.
    _published('One Dark', one.dark, {
      'base': 0x282c34,
      'window': 0x21252b, // the side bar, @level-3-color
      'codeBlock': 0x21252b,
      'text': 0xd7dae0, // one-dark-ui's highlighted text
      'accent': 0x65b1ef,
      'agentText': 0xabb2bf,
      'syntax.keyword': 0xc678dd, // hue-3
      'syntax.declaration': 0x61afef, // hue-2
      'syntax.type': 0xe5c07b, // hue-6-2
      'syntax.string': 0x98c379, // hue-4
      'syntax.number': 0xd19a66, // hue-6
      'syntax.regexp': 0x56b6c2, // hue-1
      'syntax.constant': 0xd19a66,
      'syntax.field': 0xe06c75, // hue-5
      'syntax.symbol': 0x56b6c2,
      'syntax.parameter': 0xabb2bf, // mono-1
      'syntax.meta': 0x61afef,
      'syntax.tag': 0xe06c75,
      'syntax.comment': 0x5c6370, // mono-3
      'syntax.docTag': 0xc678dd,
      'terminal.black': 0x21252b,
      'terminal.red': 0xe06c75,
      'terminal.green': 0x98c379,
      'terminal.yellow': 0xe5c07b,
      'terminal.blue': 0x61afef,
      'terminal.magenta': 0xc678dd,
      'terminal.cyan': 0x56b6c2,
      'terminal.white': 0xabb2bf,
      'terminal.brightBlack': 0x5c6370,
      'terminal.brightRed': 0xe06c75,
      'terminal.brightGreen': 0x98c379,
      'terminal.brightYellow': 0xe5c07b,
      'terminal.brightBlue': 0x61afef,
      'terminal.brightMagenta': 0xc678dd,
      'terminal.brightCyan': 0x56b6c2,
      'terminal.brightWhite': 0xd7dae0,
      'diff.background': 0x282c34,
      'diff.text': 0xabb2bf,
      'diff.insertedLine': 0x264c3a,
      'diff.insertedWord': 0x2a7144,
      'diff.deletedLine': 0x48323b,
      'diff.deletedWord': 0x753b46,
    });
    _published('One Light', one.light, {
      'base': 0xfafafa,
      'window': 0xeaeaeb, // the side bar, @level-3-color
      'codeBlock': 0xeaeaeb,
      'text': 0x383a42,
      'agentText': 0x383a42,
      'syntax.keyword': 0xa626a4, // hue-3
      'syntax.declaration': 0x4078f2, // hue-2
      'syntax.type': 0xc18401, // hue-6-2
      'syntax.string': 0x50a14f, // hue-4
      'syntax.number': 0x986801, // hue-6
      'syntax.regexp': 0x0184bc, // hue-1
      'syntax.constant': 0x986801,
      'syntax.field': 0xe45649, // hue-5
      'syntax.symbol': 0x0184bc,
      'syntax.parameter': 0x383a42, // mono-1
      'syntax.meta': 0x4078f2,
      'syntax.tag': 0xe45649,
      'syntax.comment': 0xa0a1a7, // mono-3
      'syntax.docTag': 0xa626a4,
      'terminal.black': 0x383a42,
      'terminal.red': 0xe45649,
      'terminal.green': 0x50a14f,
      'terminal.yellow': 0xc18401,
      'terminal.blue': 0x4078f2,
      'terminal.magenta': 0xa626a4,
      'terminal.cyan': 0x0184bc,
      'terminal.white': 0xa0a1a7,
      'terminal.brightBlack': 0x696c77,
      'terminal.brightRed': 0xe45649,
      'terminal.brightGreen': 0x50a14f,
      'terminal.brightYellow': 0xc18401,
      'terminal.brightBlue': 0x4078f2,
      'terminal.brightMagenta': 0xa626a4,
      'terminal.brightCyan': 0x0184bc,
      'terminal.brightWhite': 0xfafafa,
      'diff.background': 0xfafafa,
      'diff.text': 0x383a42,
      'diff.insertedLine': 0xd8fbe2,
      'diff.insertedWord': 0xb0f4c2,
      'diff.deletedLine': 0xfbe1e4,
      'diff.deletedWord': 0xfbbec5,
    });
    // @syntax-selection-color.
    expect(
      one.dark.diff.textSelection!.withValues(alpha: 1),
      const Color(0xFF3E4451),
    );
    expect(
      one.light.diff.textSelection!.withValues(alpha: 1),
      const Color(0xFFE5E5E6),
    );
  });

  test('Solarized’s code is its sixteen, and its light terminal', () {
    final solarized = builtInTheme('solarized')!;
    // altercation/solarized's table, and its Vim scheme's groups.
    const accents = {
      'syntax.keyword': 0x859900, // green
      'syntax.declaration': 0x268bd2, // blue
      'syntax.type': 0xb58900, // yellow
      'syntax.string': 0x2aa198, // cyan
      'syntax.number': 0xd33682, // magenta
      'syntax.regexp': 0xdc322f, // red
      'syntax.constant': 0x6c71c4, // violet
      'syntax.meta': 0xcb4b16, // orange
    };
    const ansi = {
      'terminal.black': 0x073642, // base02
      'terminal.red': 0xdc322f,
      'terminal.green': 0x859900,
      'terminal.yellow': 0xb58900,
      'terminal.blue': 0x268bd2,
      'terminal.magenta': 0xd33682,
      'terminal.cyan': 0x2aa198,
      'terminal.white': 0xeee8d5, // base2
      'terminal.brightRed': 0xcb4b16, // orange
      'terminal.brightMagenta': 0x6c71c4, // violet
      'terminal.brightWhite': 0xfdf6e3, // base3
    };
    _published('Solarized Dark', solarized.dark, {
      'base': 0x002b36, // base03
      'raised': 0x073642, // base02
      ...accents,
      'syntax.comment': 0x586e75, // base01
      'syntax.parameter': 0x93a1a1, // base1
      ...ansi,
    });
    _published('Solarized Light', solarized.light, {
      'base': 0xfdf6e3, // base3
      'window': 0xeee8d5, // base2
      ...accents,
      'syntax.comment': 0x93a1a1, // base1
      'syntax.parameter': 0x586e75, // base01
      ...ansi,
      'terminal.brightBlack': 0x002b36, // base03
      'terminal.brightGreen': 0x586e75, // base01
      'terminal.brightYellow': 0x657b83, // base00
      'terminal.brightBlue': 0x839496, // base0
      'terminal.brightCyan': 0x93a1a1, // base1
    });
  });

  test('Nord’s dark code and terminal are nord0 to nord15', () {
    // nordtheme/nord's sixteen; the comment is nordtheme/visual-studio-code
    // 0.19.0's.
    _published('Nord', builtInTheme('nord')!.dark, {
      'base': 0x2e3440, // nord0
      'raised': 0x3b4252, // nord1
      'lifted': 0x434c5e, // nord2
      'text': 0xeceff4, // nord6
      'syntax.keyword': 0x81a1c1, // nord9
      'syntax.tag': 0x81a1c1,
      'syntax.declaration': 0x88c0d0, // nord8
      'syntax.type': 0x8fbcbb, // nord7
      'syntax.string': 0xa3be8c, // nord14
      'syntax.number': 0xb48ead, // nord15
      'syntax.constant': 0xb48ead,
      'syntax.regexp': 0xebcb8b, // nord13
      'syntax.meta': 0xd08770, // nord12
      'syntax.comment': 0x616e88,
      'terminal.black': 0x3b4252,
      'terminal.red': 0xbf616a,
      'terminal.green': 0xa3be8c,
      'terminal.yellow': 0xebcb8b,
      'terminal.blue': 0x81a1c1,
      'terminal.magenta': 0xb48ead,
      'terminal.cyan': 0x88c0d0,
      'terminal.white': 0xe5e9f0,
      'terminal.brightBlack': 0x4c566a,
      'terminal.brightCyan': 0x8fbcbb,
      'terminal.brightWhite': 0xeceff4,
    });
  });

  test('Catppuccin is Mocha and Latte', () {
    final catppuccin = builtInTheme('catppuccin')!;
    expect(catppuccin.darkName, 'Catppuccin Mocha');
    expect(catppuccin.lightName, 'Catppuccin Latte');
    // catppuccin/palette 1.8.0; the terminals' as catppuccin/kitty's.
    _published('Mocha', catppuccin.dark, {
      'window': 0x11111b, // crust
      'base': 0x1e1e2e,
      'codeBlock': 0x181825, // mantle
      'text': 0xcdd6f4,
      'accent': 0xcba6f7, // mauve
      'syntax.keyword': 0xcba6f7,
      'syntax.declaration': 0x89b4fa, // blue
      'syntax.type': 0xf9e2af, // yellow
      'syntax.string': 0xa6e3a1, // green
      'syntax.number': 0xfab387, // peach
      'syntax.regexp': 0xf5c2e7, // pink
      'syntax.field': 0xb4befe, // lavender
      'syntax.symbol': 0xf2cdcd, // flamingo
      'syntax.parameter': 0xeba0ac, // maroon
      'syntax.comment': 0x9399b2, // overlay2
      'terminal.black': 0x45475a,
      'terminal.red': 0xf38ba8,
      'terminal.green': 0xa6e3a1,
      'terminal.yellow': 0xf9e2af,
      'terminal.blue': 0x89b4fa,
      'terminal.magenta': 0xf5c2e7,
      'terminal.cyan': 0x94e2d5,
      'terminal.white': 0xbac2de,
      'terminal.brightBlack': 0x585b70,
      'terminal.brightWhite': 0xa6adc8,
    });
    _published('Latte', catppuccin.light, {
      'window': 0xdce0e8, // crust
      'base': 0xeff1f5,
      'raised': 0xe6e9ef, // mantle
      'text': 0x4c4f69,
      'accent': 0x8839ef, // mauve
      'syntax.keyword': 0x8839ef,
      'syntax.declaration': 0x1e66f5, // blue
      'syntax.type': 0xdf8e1d, // yellow
      'syntax.string': 0x40a02b, // green
      'syntax.number': 0xfe640b, // peach
      'syntax.regexp': 0xea76cb, // pink
      'syntax.field': 0x7287fd, // lavender
      'syntax.symbol': 0xdd7878, // flamingo
      'syntax.parameter': 0xe64553, // maroon
      'syntax.comment': 0x7c7f93, // overlay2
      'terminal.black': 0x5c5f77,
      'terminal.red': 0xd20f39,
      'terminal.green': 0x40a02b,
      'terminal.yellow': 0xdf8e1d,
      'terminal.blue': 0x1e66f5,
      'terminal.magenta': 0xea76cb,
      'terminal.cyan': 0x179299,
      'terminal.white': 0xacb0be,
      'terminal.brightBlack': 0x6c6f85,
      'terminal.brightGreen': 0x40a02b,
      'terminal.brightYellow': 0xdf8e1d,
      'terminal.brightMagenta': 0xea76cb,
      'terminal.brightWhite': 0xbcc0cc,
    });
  });

  test('code’s colors, the terminal’s, a diff’s and the body text are '
      'no pair of the contrast warnings', () {
    // Each drawn in the pane's own fill, where nothing could read it.
    final t = builtInTheme('tokyo-night')!.light;
    final hidden = withColors(t, {
      for (final name in tokenColors(t).keys)
        if (name.startsWith('syntax.') ||
            name.startsWith('terminal.') ||
            name.startsWith('diff.') ||
            name == 'agentText')
          name: t.base,
    });
    expect(hidden.ink(Capture.comment).color, t.base);
    expect(contrastWarnings(hidden), isEmpty);
  });

  test('a theme file keeps the terminal text of the theme it starts '
      'from', () {
    final f = readThemeFile('T.json', '{"from": "tokyo-night"}');
    expect(f.theme!.light.terminal.foreground, const Color(0xFF3760BF));
  });
}

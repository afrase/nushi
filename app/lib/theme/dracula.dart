import 'package:flutter/widgets.dart';

import 'package:nushi/theme/diff_colors.dart';
import 'package:nushi/theme/terminal_colors.dart';
import 'package:nushi/theme/tokens.dart';

// Dracula as its authors publish it (ADR 0086): Classic for the dark set
// and Alucard, its official light one, for the light (draculatheme.com's
// spec; docs/development.md's Dependencies; MIT). What the theme is known
// by is as published: the background, the text, the selection (a diff's
// selected code's, at 0.8 so a changed word shows through), code's colors
// by the project's written syntax spec, the terminal's sixteen, and a
// diff's fills as the spec's own reference theme (dracula/cursor) lays
// them. These are not held to Nushi's contrast floors
// (`published_colors_test`). The website's shorter table of code's colors
// has numbers in orange and markup's tags in cyan; the written spec and
// every theme the project ships have them in purple and pink, as here.
//
// Nushi's own roles pick from the same palette and the reference theme's
// surfaces: Classic's side bar is the window and code's surface, its
// floating fill the cards; Alucard's side bar is too dark a frame for its
// inks, so its window is the activity bar's fill. Purple is the accent,
// cyan links and what runs, orange waits, green is done, red failed, pink
// a subagent's. Where an ink reads under AA on a fill it sits on, it is
// the palette's with its lightness alone moved, by the least that holds;
// the list is ADR 0086's.

/// Dracula’s dark set: Dracula Classic.
const draculaDark = Tokens(
  brightness: Brightness.dark,
  window: Color(0xFF21222C),
  base: Color(0xFF282A36),
  raised: Color(0xFF343746),
  lifted: Color(0xFF424450),
  selected: Color(0xFF404355),
  text: Color(0xFFF8F8F2),
  textSecondary: Color(0xFFD1D6E0),
  textMuted: Color(0xFFAAB3CE),
  link: Color(0xFF8BE9FD),
  onAccent: Color(0xFF282A36),
  fieldFill: Color(0xFF21222C),
  fieldBorder: Color(0xFF6272A4),
  fieldBorderHover: Color(0xFFBD93F9),
  grip: Color(0xFF6272A4),
  accent: Color(0xFFC4A1F9),
  accentSoft: Color(0xFF494161),
  accentInk: Color(0xFFD6ACFF),
  running: Color(0xFF8BE9FD),
  needs: Color(0xFFFFB86C),
  needsSoft: Color(0xFF4D423F),
  done: Color(0xFF50FA7B),
  doneSoft: Color(0xFF2E4940),
  idle: Color(0xFFAAB3CE),
  crashed: Color(0xFFFF9797),
  crashedSoft: Color(0xFF53333C),
  shine: Color(0xFF9AA5CE),
  shineBand: Color(0xFFF8F8F2),
  userBand: Color(0xFF494161),
  userBandText: Color(0xFFF8F8F2),
  userBandMuted: Color(0xFFD1D6E0),
  userBandCode: Color(0x1FFFB86C),
  userBandCodeBlock: Color(0xFF38364C),
  agentText: Color(0xFFF8F8F2),
  inlineCode: Color(0x1FFFB86C),
  inlineCodeText: Color(0xFFFFBC74),
  codeBlock: Color(0xFF21222C),
  toolAccent: Color(0xFF8BE9FD),
  subagentTint: Color(0xFF4D374E),
  subagentAccent: Color(0xFFFF92DF),
  findingsAccent: Color(0xFFFFB86C),
  selectionBar: Color(0xFF44475A),
  selectionBarText: Color(0xFFF8F8F2),
  selectionBarBorder: Color(0x22FFFFFF),
  selectionBarDivider: Color(0x33FFFFFF),
  shadow: Color(0x33000000),
  scrim: Color(0xDD000000),
  claude: Color(0xFFD97757),
  ante: Color(0xFFE5A426),
  ompPlug: Color(0xFFF97316),
  pi: Color(0xFF4D9ABF),
  pig: Color(0xFFFFA8B7),
  freehand: Color(0xFFE570E1),
  monogramText: Color(0xFF282A36),
  avatars: [
    Color(0xFF8491B8), // blue
    Color(0xFF8BE9FD), // teal
    Color(0xFFBD93F9), // violet
    Color(0xFFF1FA8C), // amber
    Color(0xFFFFB86C), // rust
    Color(0xFFFF79C6), // magenta
    Color(0xFFAAB3CE), // slate
    Color(0xFF50FA7B), // green
  ],
  syntax: {
    Capture.keyword: CodeInk(Color(0xFFFF79C6)),
    Capture.declaration: CodeInk(Color(0xFF50FA7B)),
    Capture.type: CodeInk(Color(0xFF8BE9FD)),
    Capture.string: CodeInk(Color(0xFFF1FA8C)),
    Capture.number: CodeInk(Color(0xFFBD93F9)),
    Capture.regexp: CodeInk(Color(0xFFFF5555)),
    Capture.constant: CodeInk(Color(0xFFBD93F9)),
    Capture.field: CodeInk(Color(0xFFF8F8F2)),
    Capture.symbol: CodeInk(Color(0xFFBD93F9)),
    Capture.parameter: CodeInk(Color(0xFFFFB86C)),
    Capture.meta: CodeInk(Color(0xFF50FA7B)),
    Capture.tag: CodeInk(Color(0xFFFF79C6)),
    Capture.comment: CodeInk(Color(0xFF6272A4)),
    Capture.docTag: CodeInk(Color(0xFFFF79C6), bold: true),
  },
  terminal: TerminalColors(
    black: Color(0xFF21222C),
    red: Color(0xFFFF5555),
    green: Color(0xFF50FA7B),
    yellow: Color(0xFFF1FA8C),
    blue: Color(0xFFBD93F9),
    magenta: Color(0xFFFF79C6),
    cyan: Color(0xFF8BE9FD),
    white: Color(0xFFF8F8F2),
    brightBlack: Color(0xFF6272A4),
    brightRed: Color(0xFFFF6E6E),
    brightGreen: Color(0xFF69FF94),
    brightYellow: Color(0xFFFFFFA5),
    brightBlue: Color(0xFFD6ACFF),
    brightMagenta: Color(0xFFFF92DF),
    brightCyan: Color(0xFFA4FFFF),
    brightWhite: Color(0xFFFFFFFF),
  ),
  diff: DiffColors(
    background: Color(0xFF282A36),
    text: Color(0xFFF8F8F2),
    gutterBackground: Color(0xFF282A36),
    gutterText: Color(0xFF6272A4),
    gutterTextChanged: Color(0xFFF8F8F2),
    insertedLine: Color(0xFF2D443F),
    insertedWord: Color(0xFF36724E),
    deletedLine: Color(0xFF432F3A),
    deletedWord: Color(0xFF723941),
    modifiedLine: Color(0xFF37354A),
    modifiedWord: Color(0xFF584C74),
    ribbonInserted: Color(0xFF305444),
    ribbonDeleted: Color(0xFF53323C),
    ribbonModified: Color(0xFF433D59),
    dividerBackground: Color(0xFF282A36),
    selection: Color(0x66C4A1F9),
    selectionOverCap: Color(0x66FFB86C),
    foldPlaceholderBackground: Color(0xFF424450),
    foldPlaceholderText: Color(0xFFAAB3CE),
    loadingBar: Color(0xFF424450),
    hoverAffordance: Color(0xFFD6ACFF),
    textSelection: Color(0xCC44475A), // the selection
  ),
);

/// Dracula’s light set: Alucard Classic.
const draculaLight = Tokens(
  brightness: Brightness.light,
  window: Color(0xFFDEDCCF),
  base: Color(0xFFFFFBEB),
  raised: Color(0xFFEFEDDC),
  lifted: Color(0xFFDEDCCF),
  selected: Color(0xFFCFCFDE),
  text: Color(0xFF1F1F1F),
  textSecondary: Color(0xFF3D3A30),
  textMuted: Color(0xFF5B5640),
  link: Color(0xFF035F86),
  onAccent: Color(0xFFFFFBEB),
  fieldFill: Color(0xFFFFFBEB),
  fieldBorder: Color(0xFFBCBAB3),
  fieldBorderHover: Color(0xFF6C664B),
  grip: Color(0xFF6C664B),
  accent: Color(0xFF644AC9),
  accentSoft: Color(0xFFD8CFE2),
  accentInk: Color(0xFF5B3FC6),
  running: Color(0xFF035F86),
  needs: Color(0xFF8F4412),
  needsSoft: Color(0xFFF2E3CD),
  done: Color(0xFF126809),
  doneSoft: Color(0xFFDEE8CC),
  idle: Color(0xFF5B5640),
  crashed: Color(0xFFA32F22),
  crashedSoft: Color(0xFFF7DECE),
  shine: Color(0xFF6C664B),
  shineBand: Color(0xFF1F1F1F),
  userBand: Color(0xFFE6DFE6),
  userBandText: Color(0xFF1F1F1F),
  userBandMuted: Color(0xFF3D3A30),
  userBandCode: Color(0x1AA34D14),
  userBandCodeBlock: Color(0xFFF2EDE8),
  agentText: Color(0xFF1F1F1F),
  inlineCode: Color(0x1AA34D14),
  inlineCodeText: Color(0xFF833E10),
  codeBlock: Color(0xFFDEDCCF),
  toolAccent: Color(0xFF036A96),
  subagentTint: Color(0xFFF4DFD8),
  subagentAccent: Color(0xFFA3144D),
  findingsAccent: Color(0xFF984813),
  selectionBar: Color(0xFF1F1F1F),
  selectionBarText: Color(0xFFFFFBEB),
  selectionBarBorder: Color(0x22FFFFFF),
  selectionBarDivider: Color(0x33FFFFFF),
  shadow: Color(0x33000000),
  scrim: Color(0xDD000000),
  claude: Color(0xFFB0582B),
  ante: Color(0xFF93640A),
  ompPlug: Color(0xFFB95008),
  pi: Color(0xFF2B769E),
  pig: Color(0xFFC0445F),
  freehand: Color(0xFFA428A1),
  monogramText: Color(0xFFFFFBEB),
  avatars: [
    Color(0xFF7D57D5), // blue
    Color(0xFF036A96), // teal
    Color(0xFF644AC9), // violet
    Color(0xFF846E15), // amber
    Color(0xFFA34D14), // rust
    Color(0xFFA3144D), // magenta
    Color(0xFF5B5640), // slate
    Color(0xFF14710A), // green
  ],
  syntax: {
    Capture.keyword: CodeInk(Color(0xFFA3144D)),
    Capture.declaration: CodeInk(Color(0xFF14710A)),
    Capture.type: CodeInk(Color(0xFF036A96)),
    Capture.string: CodeInk(Color(0xFF846E15)),
    Capture.number: CodeInk(Color(0xFF644AC9)),
    Capture.regexp: CodeInk(Color(0xFFCB3A2A)),
    Capture.constant: CodeInk(Color(0xFF644AC9)),
    Capture.field: CodeInk(Color(0xFF1F1F1F)),
    Capture.symbol: CodeInk(Color(0xFF644AC9)),
    Capture.parameter: CodeInk(Color(0xFFA34D14)),
    Capture.meta: CodeInk(Color(0xFF14710A)),
    Capture.tag: CodeInk(Color(0xFFA3144D)),
    Capture.comment: CodeInk(Color(0xFF6C664B)),
    Capture.docTag: CodeInk(Color(0xFFA3144D), bold: true),
  },
  terminal: TerminalColors(
    black: Color(0xFFFFFBEB),
    red: Color(0xFFCB3A2A),
    green: Color(0xFF14710A),
    yellow: Color(0xFF846E15),
    blue: Color(0xFF644AC9),
    magenta: Color(0xFFA3144D),
    cyan: Color(0xFF036A96),
    white: Color(0xFF1F1F1F),
    brightBlack: Color(0xFF6C664B),
    brightRed: Color(0xFFD74C3D),
    brightGreen: Color(0xFF198D0C),
    brightYellow: Color(0xFF9E841A),
    brightBlue: Color(0xFF7862D0),
    brightMagenta: Color(0xFFBF185A),
    brightCyan: Color(0xFF047FB4),
    brightWhite: Color(0xFF2C2B31),
  ),
  diff: DiffColors(
    background: Color(0xFFFFFBEB),
    text: Color(0xFF1F1F1F),
    gutterBackground: Color(0xFFFFFBEB),
    gutterText: Color(0xFF6C664B),
    gutterTextChanged: Color(0xFF1F1F1F),
    insertedLine: Color(0xFFE2EACF),
    insertedWord: Color(0xFFAECC9E),
    deletedLine: Color(0xFFF8E3D3),
    deletedWord: Color(0xFFEDB9A9),
    modifiedLine: Color(0xFFF0E9E8),
    modifiedWord: Color(0xFFD4C9E1),
    ribbonInserted: Color(0xFFD0E0BE),
    ribbonDeleted: Color(0xFFF4D4C4),
    ribbonModified: Color(0xFFE6DEE6),
    dividerBackground: Color(0xFFFFFBEB),
    selection: Color(0x66644AC9),
    selectionOverCap: Color(0x668F4412),
    foldPlaceholderBackground: Color(0xFFDEDCCF),
    foldPlaceholderText: Color(0xFF5B5640),
    loadingBar: Color(0xFFDEDCCF),
    hoverAffordance: Color(0xFF5B3FC6),
    textSelection: Color(0xCCCFCFDE), // the selection
  ),
);

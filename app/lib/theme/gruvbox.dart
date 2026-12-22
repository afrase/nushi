import 'package:flutter/widgets.dart';

import 'package:nushi/theme/diff_colors.dart';
import 'package:nushi/theme/terminal_colors.dart';
import 'package:nushi/theme/tokens.dart';

// Gruvbox as its author publishes it (ADR 0086): the medium contrast of
// morhetz/gruvbox (MIT/X11; docs/development.md's Dependencies), dark and
// light, from its Vim scheme. What the theme is known by is as published:
// the background (dark0, light0, the panes), the text of the transcript,
// code, diffs and the terminal (dark's light1, light's dark1), the
// selection (Visual's fill, at 0.8 so a changed word shows through),
// code's colors by the scheme's own groups and the terminal's sixteen.
// Vim draws a diff's lines in reverse video, which leaves code no color of
// its own, so a diff's fills are its VS Code port's (jdinhify's, MIT): the
// set's green and red at 48 of 255 over the pane, a changed word the same
// tint once more. These are not held to Nushi's contrast floors
// (`published_colors_test`).
//
// Nushi's own roles pick from the same palette: the window and code's
// surface are dark0_hard and light1, the cards the soft contrast's
// background, blue the accent, links and what runs, yellow waits, green
// is done, red failed, purple a subagent's, aqua a tool call's, orange
// inline code; the open chat and your own messages are blue over the pane.
// Where an ink reads under AA on a fill it sits on, it is the palette's
// with its lightness alone moved, by the least that holds; the list is ADR
// 0086's. The palette's green is a yellow one (hue 61), so GitHub's good
// states (`githubGood`) are a true green (hue 130) as soft as its aqua.

/// Gruvbox’s dark set, medium contrast.
const gruvboxDark = Tokens(
  brightness: Brightness.dark,
  window: Color(0xFF1D2021),
  base: Color(0xFF282828),
  raised: Color(0xFF32302F),
  lifted: Color(0xFF3C3836),
  segment: Color(0xFF504945),
  selected: Color(0xFF45403D),
  text: Color(0xFFEBDBB2),
  textSecondary: Color(0xFFD4C4A2),
  textMuted: Color(0xFFBDAE93),
  link: Color(0xFF97B3A8),
  onAccent: Color(0xFF1D2021),
  fieldFill: Color(0xFF1D2021),
  fieldBorder: Color(0xFF504945),
  fieldBorderHover: Color(0xFF7C6F64),
  grip: Color(0xFF7C6F64),
  accent: Color(0xFF8AAC9F),
  accentSoft: Color(0xFF304142),
  accentInk: Color(0xFF97B3A8),
  running: Color(0xFF97B3A8),
  needs: Color(0xFFFABD2F),
  needsSoft: Color(0xFF4C4129),
  done: Color(0xFFB8BB26),
  doneSoft: Color(0xFF404128),
  githubGood: Color(0xFF69BF77),
  idle: Color(0xFFBDAE93),
  crashed: Color(0xFFFD8E80),
  crashedSoft: Color(0xFF522F2A),
  shine: Color(0xFF928374),
  shineBand: Color(0xFFEBDBB2),
  userBand: Color(0xFF304142),
  userBandText: Color(0xFFEBDBB2),
  userBandMuted: Color(0xFFD4C4A2),
  userBandCode: Color(0x1FFE8019),
  userBandCodeBlock: Color(0xFF2C3435),
  agentText: Color(0xFFEBDBB2),
  inlineCode: Color(0x1FFE8019),
  inlineCodeText: Color(0xFFFEA861),
  codeBlock: Color(0xFF1D2021),
  toolAccent: Color(0xFF8EC07C),
  subagentTint: Color(0xFF4A3B3F),
  subagentAccent: Color(0xFFD998AA),
  findingsAccent: Color(0xFFFABD2F),
  selectionBar: Color(0xFF3C3836),
  selectionBarText: Color(0xFFEBDBB2),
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
  monogramText: Color(0xFF1D2021),
  avatars: [
    Color(0xFF83A598), // blue
    Color(0xFF8EC07C), // teal
    Color(0xFFBC7796), // violet
    Color(0xFFFABD2F), // amber
    Color(0xFFFE8019), // rust
    Color(0xFFD3869B), // magenta
    Color(0xFFBDAE93), // slate
    Color(0xFFB8BB26), // green
  ],
  syntax: {
    Capture.keyword: CodeInk(Color(0xFFFB4934)),
    Capture.declaration: CodeInk(Color(0xFFB8BB26)),
    Capture.type: CodeInk(Color(0xFFFABD2F)),
    Capture.string: CodeInk(Color(0xFFB8BB26)),
    Capture.number: CodeInk(Color(0xFFD3869B)),
    Capture.regexp: CodeInk(Color(0xFF8EC07C)),
    Capture.constant: CodeInk(Color(0xFFD3869B)),
    Capture.field: CodeInk(Color(0xFF83A598)),
    Capture.symbol: CodeInk(Color(0xFFD3869B)),
    Capture.parameter: CodeInk(Color(0xFFEBDBB2)),
    Capture.meta: CodeInk(Color(0xFF8EC07C)),
    Capture.tag: CodeInk(Color(0xFF8EC07C)),
    Capture.comment: CodeInk(Color(0xFF928374)),
    Capture.docTag: CodeInk(Color(0xFF8EC07C), bold: true),
  },
  terminal: TerminalColors(
    black: Color(0xFF282828),
    red: Color(0xFFCC241D),
    green: Color(0xFF98971A),
    yellow: Color(0xFFD79921),
    blue: Color(0xFF458588),
    magenta: Color(0xFFB16286),
    cyan: Color(0xFF689D6A),
    white: Color(0xFFA89984),
    brightBlack: Color(0xFF928374),
    brightRed: Color(0xFFFB4934),
    brightGreen: Color(0xFFB8BB26),
    brightYellow: Color(0xFFFABD2F),
    brightBlue: Color(0xFF83A598),
    brightMagenta: Color(0xFFD3869B),
    brightCyan: Color(0xFF8EC07C),
    brightWhite: Color(0xFFEBDBB2),
  ),
  diff: DiffColors(
    background: Color(0xFF282828),
    text: Color(0xFFEBDBB2),
    gutterBackground: Color(0xFF282828),
    gutterText: Color(0xFF7C6F64),
    gutterTextChanged: Color(0xFFEBDBB2),
    insertedLine: Color(0xFF434428),
    insertedWord: Color(0xFF595A28),
    deletedLine: Color(0xFF502E2A),
    deletedWord: Color(0xFF70332C),
    modifiedLine: Color(0xFF313433),
    modifiedWord: Color(0xFF45504C),
    ribbonInserted: Color(0xFF4B4C28),
    ribbonDeleted: Color(0xFF5B302B),
    ribbonModified: Color(0xFF383E3C),
    dividerBackground: Color(0xFF282828),
    selection: Color(0x668AAC9F),
    selectionOverCap: Color(0x66FABD2F),
    foldPlaceholderBackground: Color(0xFF3C3836),
    foldPlaceholderText: Color(0xFFBDAE93),
    loadingBar: Color(0xFF3C3836),
    hoverAffordance: Color(0xFF97B3A8),
    textSelection: Color(0xCC665C54), // the selection
  ),
);

/// Gruvbox’s light set, medium contrast.
const gruvboxLight = Tokens(
  brightness: Brightness.light,
  window: Color(0xFFEBDBB2),
  base: Color(0xFFFBF1C7),
  raised: Color(0xFFF2E5BC),
  lifted: Color(0xFFE0D0AA),
  selected: Color(0xFFDCCBA6),
  text: Color(0xFF3C3836),
  textSecondary: Color(0xFF4D4642),
  textMuted: Color(0xFF5E554E),
  link: Color(0xFF065E6F),
  onAccent: Color(0xFFFBF1C7),
  fieldFill: Color(0xFFFBF1C7),
  fieldBorder: Color(0xFFBDAE93),
  fieldBorderHover: Color(0xFFA89984),
  grip: Color(0xFF928374),
  accent: Color(0xFF076678),
  accentSoft: Color(0xFFCAD4B6),
  accentInk: Color(0xFF065E6F),
  running: Color(0xFF065E6F),
  needs: Color(0xFF784E0D),
  needsSoft: Color(0xFFF2DB9E),
  done: Color(0xFF5C590B),
  doneSoft: Color(0xFFE2DA9C),
  githubGood: Color(0xFF266330),
  githubGoodSoft: Color(0xFFD2E1AD),
  idle: Color(0xFF5E554E),
  crashed: Color(0xFF9D0006),
  crashedSoft: Color(0xFFF3CEAA),
  shine: Color(0xFF7C6F64),
  shineBand: Color(0xFF3C3836),
  userBand: Color(0xFFCAD4B6),
  userBandText: Color(0xFF3C3836),
  userBandMuted: Color(0xFF4D4642),
  userBandCode: Color(0x1AAF3A03),
  userBandCodeBlock: Color(0xFFE2E2BE),
  agentText: Color(0xFF3C3836),
  inlineCode: Color(0x1AAF3A03),
  inlineCodeText: Color(0xFF8E2F02),
  codeBlock: Color(0xFFEBDBB2),
  toolAccent: Color(0xFF427B58),
  subagentTint: Color(0xFFE9CFB7),
  subagentAccent: Color(0xFF8B3D6E),
  findingsAccent: Color(0xFF7F530E),
  selectionBar: Color(0xFF3C3836),
  selectionBarText: Color(0xFFFBF1C7),
  selectionBarBorder: Color(0x22FFFFFF),
  selectionBarDivider: Color(0x33FFFFFF),
  shadow: Color(0x33000000),
  scrim: Color(0xDD000000),
  claude: Color(0xFFB0582B),
  ante: Color(0xFF93640A),
  ompPlug: Color(0xFFB95008),
  pi: Color(0xFF2B769E),
  pig: Color(0xFFC14761),
  freehand: Color(0xFFA428A1),
  monogramText: Color(0xFFFBF1C7),
  avatars: [
    Color(0xFF076678), // blue
    Color(0xFF427B58), // teal
    Color(0xFF8F3F71), // violet
    Color(0xFF9C6611), // amber
    Color(0xFFAF3A03), // rust
    Color(0xFFCC241D), // magenta
    Color(0xFF5E554E), // slate
    Color(0xFF79740E), // green
  ],
  syntax: {
    Capture.keyword: CodeInk(Color(0xFF9D0006)),
    Capture.declaration: CodeInk(Color(0xFF79740E)),
    Capture.type: CodeInk(Color(0xFFB57614)),
    Capture.string: CodeInk(Color(0xFF79740E)),
    Capture.number: CodeInk(Color(0xFF8F3F71)),
    Capture.regexp: CodeInk(Color(0xFF427B58)),
    Capture.constant: CodeInk(Color(0xFF8F3F71)),
    Capture.field: CodeInk(Color(0xFF076678)),
    Capture.symbol: CodeInk(Color(0xFF8F3F71)),
    Capture.parameter: CodeInk(Color(0xFF3C3836)),
    Capture.meta: CodeInk(Color(0xFF427B58)),
    Capture.tag: CodeInk(Color(0xFF427B58)),
    Capture.comment: CodeInk(Color(0xFF928374)),
    Capture.docTag: CodeInk(Color(0xFF427B58), bold: true),
  },
  terminal: TerminalColors(
    black: Color(0xFFFBF1C7),
    red: Color(0xFFCC241D),
    green: Color(0xFF98971A),
    yellow: Color(0xFFD79921),
    blue: Color(0xFF458588),
    magenta: Color(0xFFB16286),
    cyan: Color(0xFF689D6A),
    white: Color(0xFF7C6F64),
    brightBlack: Color(0xFF928374),
    brightRed: Color(0xFF9D0006),
    brightGreen: Color(0xFF79740E),
    brightYellow: Color(0xFFB57614),
    brightBlue: Color(0xFF076678),
    brightMagenta: Color(0xFF8F3F71),
    brightCyan: Color(0xFF427B58),
    brightWhite: Color(0xFF3C3836),
  ),
  diff: DiffColors(
    background: Color(0xFFFBF1C7),
    text: Color(0xFF3C3836),
    gutterBackground: Color(0xFFFBF1C7),
    gutterText: Color(0xFFA89984),
    gutterTextChanged: Color(0xFF3C3836),
    insertedLine: Color(0xFFE3D9A4),
    insertedWord: Color(0xFFCFC688),
    deletedLine: Color(0xFFE9C4A3),
    deletedWord: Color(0xFFDB9F85),
    modifiedLine: Color(0xFFE3E3BF),
    modifiedWord: Color(0xFFB7CAB1),
    ribbonInserted: Color(0xFFDCD29A),
    ribbonDeleted: Color(0xFFE4B798),
    ribbonModified: Color(0xFFD4DABA),
    dividerBackground: Color(0xFFFBF1C7),
    selection: Color(0x66076678),
    selectionOverCap: Color(0x66784E0D),
    foldPlaceholderBackground: Color(0xFFE0D0AA),
    foldPlaceholderText: Color(0xFF5E554E),
    loadingBar: Color(0xFFE0D0AA),
    hoverAffordance: Color(0xFF065E6F),
    textSelection: Color(0xCCBDAE93), // the selection
  ),
);

import 'package:flutter/widgets.dart';

import 'package:nushi/theme/diff_colors.dart';
import 'package:nushi/theme/terminal_colors.dart';
import 'package:nushi/theme/tokens.dart';

// One Dark and One Light as Atom shipped them (ADR 0086): the colors of
// atom/one-dark-syntax and atom/one-light-syntax (MIT;
// docs/development.md's Dependencies), their HSL worked out to RGB. What
// the themes are known by is as published: the background, the text of the
// transcript, code, diffs and the terminal, the selection (a diff's
// selected code's, at 0.8 so a changed word shows through), code's colors
// by their own rules, and a diff's fills as Atom's GitHub package lays
// them over any theme. These are not held to Nushi's contrast floors
// (`published_colors_test`). Atom published no terminal colors, so the
// sixteen are its code's: red, green, the class names' orange as yellow,
// blue, purple, cyan and the greys, the bright ones the same.
//
// Nushi's own roles pick from the same palette and from Atom's One UI
// themes: the window and code's surface are their side bar's and tabs',
// and the dark set's labels are its highlighted text (#D7DAE0). Blue is
// the accent, links and what runs, orange waits, green is done, red
// failed, purple a subagent's, cyan a tool call's. The other surfaces are
// the background, its lightness alone stepped, as Atom's own are. Where an
// ink reads under AA on a fill it sits on, it is the palette's with its
// lightness alone moved, by the least that holds; the list is ADR 0086's.
//
// One Dark's green is a yellow one (hue 95), so GitHub's good states
// (`githubGood`) are a true green (hue 130) of its saturation and
// lightness.

/// Atom’s One Dark.
const oneDark = Tokens(
  brightness: Brightness.dark,
  window: Color(0xFF21252B),
  base: Color(0xFF282C34),
  raised: Color(0xFF2D323B),
  lifted: Color(0xFF363C47),
  selected: Color(0xFF3B414C),
  text: Color(0xFFD7DAE0),
  textSecondary: Color(0xFFC1C6D0),
  textMuted: Color(0xFFABB2BF),
  link: Color(0xFF68B3F0),
  onAccent: Color(0xFF21252B),
  fieldFill: Color(0xFF1F2228),
  fieldBorder: Color(0xFF474E5C),
  fieldBorderHover: Color(0xFF5C6370),
  grip: Color(0xFF5C6370),
  accent: Color(0xFF65B1EF),
  accentSoft: Color(0xFF324254),
  accentInk: Color(0xFF68B3F0),
  running: Color(0xFF68B3F0),
  needs: Color(0xFFE5C07B),
  needsSoft: Color(0xFF44423F),
  done: Color(0xFF98C379),
  doneSoft: Color(0xFF3B4640),
  githubGood: Color(0xFF79C386),
  idle: Color(0xFFABB2BF),
  crashed: Color(0xFFE9959C),
  crashedSoft: Color(0xFF4D3941),
  shine: Color(0xFF828997),
  shineBand: Color(0xFFD7DAE0),
  userBand: Color(0xFF324254),
  userBandText: Color(0xFFD7DAE0),
  userBandMuted: Color(0xFFC1C6D0),
  userBandCode: Color(0x1FD19A66),
  userBandCodeBlock: Color(0xFF2D3744),
  agentText: Color(0xFFABB2BF),
  inlineCode: Color(0x1FD19A66),
  inlineCodeText: Color(0xFFDEB691),
  codeBlock: Color(0xFF21252B),
  toolAccent: Color(0xFF56B6C2),
  subagentTint: Color(0xFF443A52),
  subagentAccent: Color(0xFFD396E5),
  findingsAccent: Color(0xFFE5C07B),
  selectionBar: Color(0xFF3E4451),
  selectionBarText: Color(0xFFD7DAE0),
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
  monogramText: Color(0xFF21252B),
  avatars: [
    Color(0xFF61AFEF), // blue
    Color(0xFF56B6C2), // teal
    Color(0xFFC678DD), // violet
    Color(0xFFE5C07B), // amber
    Color(0xFFD19A66), // rust
    Color(0xFFE06C75), // magenta
    Color(0xFFABB2BF), // slate
    Color(0xFF98C379), // green
  ],
  syntax: {
    Capture.keyword: CodeInk(Color(0xFFC678DD)),
    Capture.declaration: CodeInk(Color(0xFF61AFEF)),
    Capture.type: CodeInk(Color(0xFFE5C07B)),
    Capture.string: CodeInk(Color(0xFF98C379)),
    Capture.number: CodeInk(Color(0xFFD19A66)),
    Capture.regexp: CodeInk(Color(0xFF56B6C2)),
    Capture.constant: CodeInk(Color(0xFFD19A66)),
    Capture.field: CodeInk(Color(0xFFE06C75)),
    Capture.symbol: CodeInk(Color(0xFF56B6C2)),
    Capture.parameter: CodeInk(Color(0xFFABB2BF)),
    Capture.meta: CodeInk(Color(0xFF61AFEF)),
    Capture.tag: CodeInk(Color(0xFFE06C75)),
    Capture.comment: CodeInk(Color(0xFF5C6370)),
    Capture.docTag: CodeInk(Color(0xFFC678DD), bold: true),
  },
  terminal: TerminalColors(
    foreground: Color(0xFFABB2BF),
    black: Color(0xFF21252B),
    red: Color(0xFFE06C75),
    green: Color(0xFF98C379),
    yellow: Color(0xFFE5C07B),
    blue: Color(0xFF61AFEF),
    magenta: Color(0xFFC678DD),
    cyan: Color(0xFF56B6C2),
    white: Color(0xFFABB2BF),
    brightBlack: Color(0xFF5C6370),
    brightRed: Color(0xFFE06C75),
    brightGreen: Color(0xFF98C379),
    brightYellow: Color(0xFFE5C07B),
    brightBlue: Color(0xFF61AFEF),
    brightMagenta: Color(0xFFC678DD),
    brightCyan: Color(0xFF56B6C2),
    brightWhite: Color(0xFFD7DAE0),
  ),
  diff: DiffColors(
    background: Color(0xFF282C34),
    text: Color(0xFFABB2BF),
    gutterBackground: Color(0xFF282C34),
    gutterText: Color(0xFF636D83),
    gutterTextChanged: Color(0xFFABB2BF),
    insertedLine: Color(0xFF264C3A),
    insertedWord: Color(0xFF2A7144),
    deletedLine: Color(0xFF48323B),
    deletedWord: Color(0xFF753B46),
    modifiedLine: Color(0xFF2E3947),
    modifiedWord: Color(0xFF3A5670),
    ribbonInserted: Color(0xFF27593E),
    ribbonDeleted: Color(0xFF58353F),
    ribbonModified: Color(0xFF324355),
    dividerBackground: Color(0xFF282C34),
    selection: Color(0x6665B1EF),
    selectionOverCap: Color(0x66E5C07B),
    foldPlaceholderBackground: Color(0xFF363C47),
    foldPlaceholderText: Color(0xFFABB2BF),
    loadingBar: Color(0xFF363C47),
    hoverAffordance: Color(0xFF68B3F0),
    textSelection: Color(0xCC3E4451), // the selection
  ),
);

/// Atom’s One Light, One Dark’s light set.
const oneLight = Tokens(
  brightness: Brightness.light,
  window: Color(0xFFEAEAEB),
  base: Color(0xFFFAFAFA),
  raised: Color(0xFFF2F2F2),
  lifted: Color(0xFFE5E5E6),
  selected: Color(0xFFDDDDDF),
  text: Color(0xFF383A42),
  textSecondary: Color(0xFF4A4C56),
  textMuted: Color(0xFF5D5F69),
  link: Color(0xFF1053E6),
  onAccent: Color(0xFFFFFFFF),
  fieldFill: Color(0xFFFFFFFF),
  fieldBorder: Color(0xFFC6C6C8),
  fieldBorderHover: Color(0xFFA0A1A7),
  grip: Color(0xFFA0A1A7),
  accent: Color(0xFF316DF1),
  accentSoft: Color(0xFFD5E0F8),
  accentInk: Color(0xFF1053E6),
  running: Color(0xFF1053E6),
  needs: Color(0xFF825901),
  needsSoft: Color(0xFFF1E7D2),
  done: Color(0xFF366D35),
  doneSoft: Color(0xFFD8E8D8),
  idle: Color(0xFF5D5F69),
  crashed: Color(0xFFB9291C),
  crashedSoft: Color(0xFFF6DCDA),
  shine: Color(0xFF696C77),
  shineBand: Color(0xFF383A42),
  userBand: Color(0xFFDEE6F9),
  userBandText: Color(0xFF383A42),
  userBandMuted: Color(0xFF4A4C56),
  userBandCode: Color(0x1A986801),
  userBandCodeBlock: Color(0xFFECF0FA),
  agentText: Color(0xFF383A42),
  inlineCode: Color(0x1A986801),
  inlineCodeText: Color(0xFF785201),
  codeBlock: Color(0xFFEAEAEB),
  toolAccent: Color(0xFF0184BC),
  subagentTint: Color(0xFFF0E1F0),
  subagentAccent: Color(0xFFA626A4),
  findingsAccent: Color(0xFF865C01),
  selectionBar: Color(0xFF383A42),
  selectionBarText: Color(0xFFFAFAFA),
  selectionBarBorder: Color(0x22FFFFFF),
  selectionBarDivider: Color(0x33FFFFFF),
  shadow: Color(0x33000000),
  scrim: Color(0xDD000000),
  claude: Color(0xFFB0582B),
  ante: Color(0xFF93640A),
  ompPlug: Color(0xFFB95008),
  pi: Color(0xFF2B769E),
  pig: Color(0xFFC24A64),
  freehand: Color(0xFFA428A1),
  monogramText: Color(0xFFFFFFFF),
  avatars: [
    Color(0xFF3A74F2), // blue
    Color(0xFF0183BA), // teal
    Color(0xFFA626A4), // violet
    Color(0xFFA57101), // amber
    Color(0xFFE03F31), // rust
    Color(0xFFCA1243), // magenta
    Color(0xFF5D5F69), // slate
    Color(0xFF458A44), // green
  ],
  syntax: {
    Capture.keyword: CodeInk(Color(0xFFA626A4)),
    Capture.declaration: CodeInk(Color(0xFF4078F2)),
    Capture.type: CodeInk(Color(0xFFC18401)),
    Capture.string: CodeInk(Color(0xFF50A14F)),
    Capture.number: CodeInk(Color(0xFF986801)),
    Capture.regexp: CodeInk(Color(0xFF0184BC)),
    Capture.constant: CodeInk(Color(0xFF986801)),
    Capture.field: CodeInk(Color(0xFFE45649)),
    Capture.symbol: CodeInk(Color(0xFF0184BC)),
    Capture.parameter: CodeInk(Color(0xFF383A42)),
    Capture.meta: CodeInk(Color(0xFF4078F2)),
    Capture.tag: CodeInk(Color(0xFFE45649)),
    Capture.comment: CodeInk(Color(0xFFA0A1A7)),
    Capture.docTag: CodeInk(Color(0xFFA626A4), bold: true),
  },
  terminal: TerminalColors(
    black: Color(0xFF383A42),
    red: Color(0xFFE45649),
    green: Color(0xFF50A14F),
    yellow: Color(0xFFC18401),
    blue: Color(0xFF4078F2),
    magenta: Color(0xFFA626A4),
    cyan: Color(0xFF0184BC),
    white: Color(0xFFA0A1A7),
    brightBlack: Color(0xFF696C77),
    brightRed: Color(0xFFE45649),
    brightGreen: Color(0xFF50A14F),
    brightYellow: Color(0xFFC18401),
    brightBlue: Color(0xFF4078F2),
    brightMagenta: Color(0xFFA626A4),
    brightCyan: Color(0xFF0184BC),
    brightWhite: Color(0xFFFAFAFA),
  ),
  diff: DiffColors(
    background: Color(0xFFFAFAFA),
    text: Color(0xFF383A42),
    gutterBackground: Color(0xFFFAFAFA),
    gutterText: Color(0xFF9D9D9F),
    gutterTextChanged: Color(0xFF383A42),
    insertedLine: Color(0xFFD8FBE2),
    insertedWord: Color(0xFFB0F4C2),
    deletedLine: Color(0xFFFBE1E4),
    deletedWord: Color(0xFFFBBEC5),
    modifiedLine: Color(0xFFE7EDF9),
    modifiedWord: Color(0xFFC6D6F8),
    ribbonInserted: Color(0xFFCAF9D7),
    ribbonDeleted: Color(0xFFFBD5D9),
    ribbonModified: Color(0xFFDBE5F9),
    dividerBackground: Color(0xFFFAFAFA),
    selection: Color(0x66316DF1),
    selectionOverCap: Color(0x66825901),
    foldPlaceholderBackground: Color(0xFFE5E5E6),
    foldPlaceholderText: Color(0xFF5D5F69),
    loadingBar: Color(0xFFE5E5E6),
    hoverAffordance: Color(0xFF1053E6),
    textSelection: Color(0xCCE5E5E6), // the selection
  ),
);

import 'dart:math';

import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/chats/panel_widgets.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/motion/disclosure.dart';
import 'package:nushi/motion/motion.dart';
import 'package:nushi/settings/settings.dart';

import 'details_rail_fixture.dart';
import 'fake_daemon.dart' show loadFonts;
import 'github_fixture.dart' show pull, testRepo;
import 'harness.dart';

// Folding a widget of the details column, frame by frame, in the real
// column with every kind of widget: one motion on one clock. The card's
// foot moves one way, the title and its triangle stay, the rows stay
// where they are (the clip folds over them), the cards below follow the
// foot, the first frame is the layout it started from and the last the
// one it settles in, and no frame steps further than the curve takes it.

/// Every kind of widget the column shows here, top to bottom.
const _kinds = [
  'Environment',
  'Context',
  'Changes',
  'Pull request',
  'Worktrees',
  'Background tasks',
  'MCP',
  'Artifacts',
];

final String _base = 'b' * 40;
final String _head = 'c' * 40;

RelatedWorktree _worktree(String name) => RelatedWorktree(
  path: '/Users/me/lantern/.claude/worktrees/$name',
  branch: name,
  baseCommit: _base,
  lastHead: _head,
  state: 'present',
);

/// A branch with changes, a pull request, two worktrees and MCP servers,
/// so every widget shows.
Object? _filled(Object input) => switch (input) {
  GetFolderStatusRequest() => GetFolderStatusResponse(
    git: true,
    branch: 'rail-cards',
    defaultBase: 'main',
    ahead: 2,
    files: 4,
    added: 120,
    removed: 31,
  ),
  FindChatPullRequest() => FindChatPullResponse(
    host: 'github.com',
    repo: testRepo,
    branch: 'rail-cards',
    pull: GitHubLink(
      host: 'github.com',
      repo: testRepo,
      number: 1,
      id: 'PR_1',
      pull: true,
    ),
  ),
  GetGitHubPullRequest() => GetGitHubPullResponse(pull: pull()),
  GetRelatedWorktreesRequest() => GetRelatedWorktreesResponse(
    worktrees: [_worktree('fix-rail'), _worktree('try-colors')],
  ),
  GetRelatedWorktreeStatsRequest(:final paths) =>
    GetRelatedWorktreeStatsResponse(
      stats: [
        for (final p in paths)
          RelatedWorktreeStats(path: p, files: 2, added: 14, removed: 3),
      ],
    ),
  ListMcpServersRequest() => ListMcpServersResponse(
    servers: [
      McpServer(name: 'github', scope: 'user', state: 'connected'),
      McpServer(
        name: 'web',
        scope: 'project',
        state: 'connected',
        approved: true,
      ),
      McpServer(name: 'docs', scope: 'project', state: 'failed'),
    ],
  ),
  _ => null,
};

Finder _widget(String title) =>
    inRail(find.byWidgetPredicate((w) => w is PanelWidget && w.title == title));

Finder _in(String title, Finder f) =>
    find.descendant(of: _widget(title), matching: f);

Rect? _rectOf(Finder f) {
  final found = f.evaluate();
  if (found.isEmpty) return null;
  final box = found.first.renderObject;
  if (box is! RenderBox || !box.hasSize || !box.attached) return null;
  return box.localToGlobal(Offset.zero) & box.size;
}

/// Where a widget and its neighbours are in one frame.
class _Frame {
  new(WidgetTester tester, String title, List<String> order) {
    card = _rectOf(_in(title, _cardBox))!;
    text = _rectOf(_in(title, find.text(title)))!;
    // The triangle's own box, not the turned glyph's corners.
    toggle = _rectOf(
      find.ancestor(
        of: _in(title, find.byIcon(Icons.arrow_right)),
        matching: find.byType(Transform),
      ),
    )!;
    final folds = _in(title, find.byType(Fold));
    rows = _rectOf(folds)?.top;
    grip = _rectOf(_in(title, find.byType(DragGrip)))?.left;
    final k = order.indexOf(title);
    above = k > 0 ? _rectOf(_in(order[k - 1], _cardBox)) : null;
    below = k < order.length - 1 ? _rectOf(_in(order[k + 1], _cardBox)) : null;
    scroll = _position(tester).pixels;
  }

  late final Rect card;
  late final Rect text;
  late final Rect toggle;

  /// Where the rows start: the fold's top, while there are rows.
  late final double? rows;

  /// Where the grip the pointer shows on the title row starts.
  late final double? grip;
  late final Rect? above;
  late final Rect? below;
  late final double scroll;
}

final Finder _cardBox = find.byWidgetPredicate(
  (w) => w is Container && w.clipBehavior == Clip.antiAlias,
);

ScrollPosition _position(WidgetTester tester) => tester
    .state<ScrollableState>(inRail(find.byType(Scrollable)).first)
    .position;

/// The panel's widgets top to bottom, by title.
List<String> _order() {
  final shown = [
    for (final e in inRail(find.byType(PanelWidget)).evaluate())
      (
        (e.widget as PanelWidget).title,
        (e.renderObject! as RenderBox).localToGlobal(Offset.zero).dy,
      ),
  ]..sort((a, b) => a.$2.compareTo(b.$2));
  return [for (final (t, _) in shown) t];
}

/// The steepest [Motion.size] gets, as a share of the whole move for a
/// share of its time.
final double _steepest = () {
  var most = 0.0;
  const n = 1000;
  for (var i = 0; i < n; i++) {
    final d =
        (Motion.size.transform((i + 1) / n) - Motion.size.transform(i / n)) * n;
    most = max(most, d);
  }
  return most;
}();

const _tick = Duration(milliseconds: 16);
const _eps = 0.01;

/// Clicks [title]'s title with a mouse (hovering it first, as a user's
/// pointer is) and records the settled frame before, every frame of the
/// motion and the settled frame after.
Future<(List<_Frame>, _Frame)> _click(WidgetTester tester, String title) async {
  final order = _order();
  final at = tester.getCenter(_in(title, find.text(title)));
  final mouse = await addMouse(tester, at);
  await tester.pumpAndSettle();
  final frames = [_Frame(tester, title, order)];
  await mouse.down(at);
  await mouse.up();
  await tester.pump(); // the click's frame
  frames.add(_Frame(tester, title, order));
  for (var i = 0; i < 16; i++) {
    await tester.pump(_tick);
    frames.add(_Frame(tester, title, order));
  }
  await tester.pumpAndSettle();
  final settled = _Frame(tester, title, order);
  await mouse.removePointer();
  await tester.pumpAndSettle();
  return (frames, settled);
}

/// What's wrong with [frames] of [title] folding ([folding]) or opening,
/// which settled at [settled]; empty when nothing is.
List<String> _faults(
  String title,
  List<_Frame> frames,
  _Frame settled, {
  required bool folding,
}) {
  final out = <String>[];
  final from = frames.first;
  final travel = (settled.card.bottom - from.card.bottom).abs();
  void same(String what, int i, Object? a, Object? b) {
    if (a == b) return;
    if (a is Rect && b is Rect) {
      final d = [
        a.left - b.left,
        a.top - b.top,
        a.right - b.right,
        a.bottom - b.bottom,
      ];
      if (d.every((v) => v.abs() <= _eps)) return;
    }
    if (a is double && b is double && (a - b).abs() <= _eps) return;
    out.add('frame $i: $what $b, was $a');
  }

  final gap = from.below == null ? null : from.below!.top - from.card.bottom;
  // The grip slides as far as the curve takes it (from left of an action
  // that folds away to the row's end), never jumping there.
  final gripTravel = (settled.grip! - from.grip!).abs();
  for (var i = 1; i < frames.length; i++) {
    final was = frames[i - 1];
    final f = frames[i];
    same('title', i, from.text, f.text);
    same('triangle', i, from.toggle, f.toggle);
    same('card top', i, from.card.top, f.card.top);
    same('card above', i, from.above, f.above);
    same('scroll', i, from.scroll, f.scroll);
    // The rows stay where they are while there are any.
    final rows = from.rows ?? settled.rows;
    if (f.rows != null && rows != null) same('rows', i, rows, f.rows);
    if (gap != null && f.below != null) {
      same('gap to the card below', i, gap, f.below!.top - f.card.bottom);
    }
    final step = f.card.bottom - was.card.bottom;
    if (folding ? step > _eps : step < -_eps) {
      out.add('frame $i: the foot moved $step the wrong way');
    }
    // The click's own frame moves nothing; a later one as far as the
    // curve goes in a frame at most.
    final most = i == 1
        ? _eps
        : travel *
                  _steepest *
                  _tick.inMicroseconds /
                  Motion.standard.inMicroseconds +
              0.5;
    if (step.abs() > most) {
      out.add('frame $i: the foot stepped $step, more than $most');
    }
    final slid = f.grip! - was.grip!;
    final gripMost = i == 1
        ? _eps
        : gripTravel *
                  _steepest *
                  _tick.inMicroseconds /
                  Motion.standard.inMicroseconds +
              0.5;
    if (slid.abs() > gripMost) {
      out.add('frame $i: the grip jumped $slid, more than $gripMost');
    }
  }
  // It ends where it settles, with no last frame's pop.
  final last = frames.last;
  same('foot at the end', frames.length - 1, settled.card, last.card);
  same('title at the end', frames.length - 1, settled.text, last.text);
  same('below at the end', frames.length - 1, settled.below, last.below);
  if (travel < 20) out.add('it barely moved ($travel)');
  return [for (final o in out) '$title ${folding ? 'folding' : 'opening'}: $o'];
}

/// Folds [title] and opens it again: what went wrong, if anything.
Future<List<String>> _foldAndOpen(WidgetTester tester, String title) async {
  final (folding, folded) = await _click(tester, title);
  final (opening, opened) = await _click(tester, title);
  return [
    ..._faults(title, folding, folded, folding: true),
    ..._faults(title, opening, opened, folding: false),
    // It opens to where it started.
    if (opened.card != folding.first.card)
      '$title opened to ${opened.card}, from ${folding.first.card}',
  ];
}

void main() {
  setUpAll(loadFonts);

  testWidgets('each widget folds and opens as one motion: its foot one '
      'way, the title, triangle and rows still, the cards below with it', (
    tester,
  ) async {
    final (d, _) = await railApp(
      tester,
      size: const Size(1700, 2400),
      context: fullContext,
      also: _filled,
      mcp: true,
    );
    expect(_order(), _kinds, reason: 'every kind shows');
    final faults = [
      for (final title in _kinds) ...await _foldAndOpen(tester, title),
    ];
    expect(faults, isEmpty);
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('scrolled to its end or near it, a folding widget stays '
      'under the pointer: the room it leaves is kept, the scroll stays', (
    tester,
  ) async {
    final (d, _) = await railApp(
      tester, // 1000 high: the column scrolls
      context: fullContext,
      also: _filled,
      mcp: true,
    );
    // At the end, and less than a fold's height above it: there the fold
    // reaches the end part way through, and the scroll pulled what was
    // left down from then on.
    for (final short in [0.0, 30.0]) {
      var tried = 0;
      final faults = <String>[];
      for (final title in _kinds) {
        final p = _position(tester);
        p.jumpTo(p.maxScrollExtent - short);
        await tester.pumpAndSettle();
        final shown = _rectOf(_in(title, find.text(title)));
        if (shown == null || shown.top < 0 || shown.bottom > 1000) continue;
        tried++;
        faults.addAll([
          for (final f in await _foldAndOpen(tester, title)) '$short up: $f',
        ]);
      }
      expect(faults, isEmpty);
      expect(tried, greaterThanOrEqualTo(4), reason: 'the end shows several');
    }
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets("a widget's own folds (Context's lists, Artifacts' Show more) "
      'open and fold over frames, the foot one way', (tester) async {
    final (d, _) = await railApp(
      tester,
      size: const Size(1700, 2400),
      context: fullContext,
      also: _filled,
      mcp: true,
    );
    for (final (title, label) in [
      ('Context', 'MCP tools'),
      ('Artifacts', 'Show more'),
    ]) {
      for (final opening in [true, false]) {
        final order = _order();
        final from = _Frame(tester, title, order);
        final toggle = _in(
          title,
          find.byWidgetPredicate(
            (w) => w is Text && (w.data == label || w.data == 'Show less'),
          ),
        );
        final at = tester.getRect(toggle);
        await tester.tap(toggle);
        await tester.pump();
        final frames = [from, _Frame(tester, title, order)];
        for (var i = 0; i < 16; i++) {
          await tester.pump(_tick);
          frames.add(_Frame(tester, title, order));
        }
        await tester.pumpAndSettle();
        final settled = _Frame(tester, title, order);
        final what = '$title $label ${opening ? 'opening' : 'folding'}';
        // The list's own row stays; Show more follows the rows above it.
        if (label != 'Show more') {
          expect(tester.getRect(toggle), at, reason: what);
        }
        expect(frames[1].card, from.card, reason: '$what: the click frame');
        final mid = frames[5].card.bottom;
        expect(
          mid,
          opening
              ? inExclusiveRange(from.card.bottom, settled.card.bottom)
              : inExclusiveRange(settled.card.bottom, from.card.bottom),
          reason: '$what: part way at 64 ms',
        );
        for (var i = 1; i < frames.length; i++) {
          final step = frames[i].card.bottom - frames[i - 1].card.bottom;
          expect(opening ? step : -step, greaterThan(-_eps), reason: what);
          expect(
            frames[i].below?.top,
            frames[i].below == null ? null : frames[i].card.bottom + 8,
            reason: '$what: the card below follows',
          );
        }
        expect(frames.last.card, settled.card, reason: what);
      }
    }
    await closeView(tester, d);
  }, variant: onMac);

  testWidgets('with Reduce Motion a widget folds and opens at once', (
    tester,
  ) async {
    tester.platformDispatcher.accessibilityFeaturesTestValue =
        const FakeAccessibilityFeatures(reduceMotion: true);
    addTearDown(tester.platformDispatcher.clearAccessibilityFeaturesTestValue);
    final (d, _) = await railApp(
      tester,
      size: const Size(1700, 2400),
      context: fullContext,
      also: _filled,
      mcp: true,
    );
    for (final title in _kinds) {
      for (final folding in [true, false]) {
        final (frames, settled) = await _click(tester, title);
        for (final (i, f) in frames.indexed.skip(1)) {
          expect(
            f.card,
            settled.card,
            reason: '$title ${folding ? 'folding' : 'opening'}, frame $i',
          );
          expect(f.below, settled.below, reason: '$title, frame $i');
        }
      }
    }
    await closeView(tester, d);
  }, variant: onMac);

  renderTest('the column settled open and folded, wide and narrow', (
    tester,
  ) async {
    // 1000 is the narrowest window the details show in (at 720 they hide).
    for (final width in [1700.0, 1000.0]) {
      final (d, _) = await railApp(
        tester,
        size: Size(width, 2000),
        context: fullContext,
        also: _filled,
        mcp: true,
      );
      final w = width.toInt();
      await render(tester, railPanel, 'fold_column_${w}_open');
      collapsedWidgets.value = {..._kinds};
      await tester.pumpAndSettle();
      await render(tester, railPanel, 'fold_column_${w}_folded');
      collapsedWidgets.value = {'Changes', 'Pull request', 'MCP'};
      await tester.pumpAndSettle();
      await render(tester, railPanel, 'fold_column_${w}_some');
      await closeView(tester, d);
    }
  }, variant: onMac);
}

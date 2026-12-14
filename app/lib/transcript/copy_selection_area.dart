import 'package:flutter/scheduler.dart';
import 'package:flutter/services.dart';
import 'package:nushi/composer/area_spot.dart';
import 'package:nushi/composer/replies.dart';
import 'package:nushi/composer/selection_float.dart';
import 'package:nushi/editor/source_menu.dart' show SourceActions;
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/settings/settings.dart';
import 'package:nushi/transcript/copy_selection.dart';

/// A [SelectionArea] over [child] that copies as the transcript does: ⌘C
/// (Control and C too) and the menu's Copy in the setting's form
/// ([copySelectionAs]), ⇧⌘C and the menu's second Copy in the other
/// (selectionText). For the views that show Markdown outside a chat: a
/// `.md` preview, a GitHub issue, a pull request's description and
/// comments, a Jira issue.
///
/// With [quote] (a `.md` preview in the Files pane), text selected has the
/// selection toolbar over it, as a file's source has (`SourceReply`): its
/// Quote, or Q, opens the reply box there, and what's written goes to the
/// chat's box as a reply card quoting the selection as Markdown with the
/// file's path ([SourceActions.quoteRendered]). The toolbar follows the
/// selection as the view scrolls (the child's [SpotArea] says where it
/// is), stays at the edge the selection went past, and goes only with the
/// selection. A press in the view closes the box; Escape closes it, and
/// the focus comes back to the text.
class CopySelectionArea extends StatefulWidget {
  /// [child] selectable, copied as the transcript copies.
  const new({required this.child, super.key, this.quote});

  final Widget child;

  /// The file, and where a quote goes; null: no Quote.
  final SourceActions? quote;

  @override
  State<CopySelectionArea> createState() => _CopySelectionAreaState();
}

class _CopySelectionAreaState extends State<CopySelectionArea> {
  final _area = GlobalKey<SelectionAreaState>();
  late final _focus = FocusNode(debugLabel: 'selection', onKeyEvent: _key);
  final _spot = AreaSpot();
  String _selected = ''; // the selection's plain text
  bool _down = false; // a pointer is down on the view
  Rect? _at; // where the toolbar was offered, while it shows
  String? _quoting; // the selection's Markdown, while the box is open
  bool _spent = false; // the box closed on this selection: no toolbar
  ReplyAnchor _anchor = ReplyAnchor();

  @override
  void dispose() {
    _focus.dispose();
    _spot.dispose();
    super.dispose();
  }

  /// What is selected in [form], read only on a copy: '' for nothing,
  /// which leaves ⌘C to the area's own copy.
  String _text(CopyForm form) {
    final box = _area.currentContext?.findRenderObject();
    return box == null ? '' : selectionText(box, form);
  }

  bool get _quotes => widget.quote?.quotes ?? false;

  KeyEventResult _key(FocusNode node, KeyEvent e) {
    if (_quoteKey(e)) return KeyEventResult.handled;
    return copyKeys(e, form: copyForm(), text: _text, control: true);
  }

  /// Q, no modifier, with text selected and no box open: opens one, as
  /// the toolbar's Quote does.
  bool _quoteKey(KeyEvent e) {
    final keys = HardwareKeyboard.instance;
    if (e is KeyUpEvent ||
        e.logicalKey != LogicalKeyboardKey.keyQ ||
        keys.isMetaPressed ||
        keys.isControlPressed ||
        keys.isAltPressed ||
        keys.isShiftPressed ||
        _quoting != null ||
        !_quotes ||
        _selected.trim().isEmpty) {
      return false;
    }
    if (e is KeyDownEvent) _open();
    return true;
  }

  /// The selection changed, or a press ended: the toolbar shows over a
  /// selection once no pointer is down (the area reports it a frame after
  /// the press ends), and goes once nothing is selected. Not again over
  /// the selection a box was just closed on.
  void _offer() {
    if (!mounted || !_quotes || _quoting != null) return;
    if (_selected.trim().isEmpty) {
      if (_at != null) _set(() => _at = null);
      return;
    }
    if (_down || _spent || _at != null) return;
    if (_place() case final at?) _set(() => _at = at);
  }

  /// [fn] in a setState, after the frame when the area reports a change
  /// while the tree is being built or laid out (its text came again).
  void _set(VoidCallback fn) {
    if (SchedulerBinding.instance.schedulerPhase !=
        SchedulerPhase.persistentCallbacks) {
      setState(fn);
      return;
    }
    SchedulerBinding.instance.addPostFrameCallback((_) {
      if (mounted) setState(fn);
    });
  }

  /// The selection's place in this box, null with none.
  Rect? _place() {
    final box = context.findRenderObject() as RenderBox?;
    return box == null || !box.hasSize ? null : _spot.rectIn(box);
  }

  /// Opens the reply box on the selection, where it is.
  void _open() {
    final markdown = _text(CopyForm.markdown).trim();
    if (markdown.isEmpty) return;
    setState(() {
      _at = _place() ?? _at;
      _quoting = markdown;
      _anchor = ReplyAnchor();
    });
  }

  /// The box closed (sent, or Escape): the focus goes back to the text,
  /// and the toolbar comes again with the next selection.
  void _close() {
    setState(() {
      _at = _quoting = null;
      _spent = true;
    });
    _focus.requestFocus();
  }

  void _pointerDown(PointerDownEvent _) {
    _down = true;
    _spent = false;
    // A press in the view closes the box, as in the transcript.
    if (_quoting != null) setState(() => _at = _quoting = null);
  }

  void _pointerUp() {
    _down = false;
    _offer();
  }

  @override
  Widget build(BuildContext context) {
    final area = SelectionArea(
      key: _area,
      focusNode: _focus,
      contextMenuBuilder: (context, region) =>
          AdaptiveTextSelectionToolbar.buttonItems(
            anchors: region.contextMenuAnchors,
            buttonItems: selectionMenuItems(
              region,
              form: copyForm(),
              text: _text,
            ),
          ),
      onSelectionChanged: (c) {
        final text = c?.plainText ?? '';
        if (text != _selected) _spent = false;
        _selected = text;
        _offer();
      },
      child: widget.child,
    );
    final quote = widget.quote;
    if (quote == null) return area;
    final at = _at;
    final quoting = _quoting;
    return Stack(
      children: [
        NotificationListener(
          onNotification: _spot.scrolled,
          child: Listener(
            onPointerDown: _pointerDown,
            onPointerUp: (_) => _pointerUp(),
            onPointerCancel: (_) => _pointerUp(),
            child: AreaSpot.scope(_spot, area),
          ),
        ),
        if (at != null)
          SelectionFloat(
            at: at,
            anchor: quoting == null ? null : _anchor,
            spot: _spot,
            child: quoting == null
                ? SelectionToolbar(onReply: _open, reply: 'Quote')
                : ReplyBox(
                    quote: quoting,
                    onReply: (r) => quote.quote(context, (
                      quote: quote.quoteRendered(quoting).quote,
                      text: r.text,
                      from: '',
                    )),
                    onClose: _close,
                  ),
          ),
      ],
    );
  }
}

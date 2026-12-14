import 'dart:async';

import 'package:flutter/gestures.dart';
import 'package:flutter/scheduler.dart';
import 'package:flutter/services.dart';
import 'package:nushi/composer/area_spot.dart';
import 'package:nushi/composer/replies.dart';
import 'package:nushi/composer/selection_float.dart';
import 'package:nushi/composer/type_to_box.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/keys/vim_chat_keys.dart';
import 'package:nushi/motion/paced.dart';
import 'package:nushi/settings/settings.dart';
import 'package:nushi/transcript/copy_selection.dart';
import 'package:nushi/transcript/typed.dart';
import 'package:nushi/transcript/vim/transcript_vim.dart';

part 'transcript_selection_touch.dart';
part 'transcript_selection_vim.dart';

/// How wide the scrollbar's strip is, at the transcript's right edge.
const _scrollbarEdge = 16.0;

/// The transcript's one selection across its entries ([child]), and what
/// it offers: a toolbar above selected text to ask a side chat about it
/// ([onSide]) or to reply to it ([onReply]), and the reply box; selected
/// by touch, the selection's own menu has those beside Copy. ⌘C copies it
/// in the setting's form ([copySelectionAs]), ⇧⌘C in the other; R opens
/// the reply box, as Reply does. With [vim], the
/// Vim keys' mode takes its keys first and its focus, and its `y`, `r`
/// and `s` act on the selection here (VimSelection). Pacing holds while
/// a pointer is down, text is selected or the mode is on. It spans the
/// transcript's box, where the toolbar is placed: it follows the selection
/// as the transcript scrolls (the child's [SpotArea] says where it is),
/// stays at the edge the selection went past, [clear] inside it, and goes
/// once nothing is selected or a press starts a new selection (a press on
/// the scrollbar keeps it). A mouse's press on the transcript closes the
/// reply box; a touch's scroll leaves it, and a tap closes it only while
/// it's empty (_Touch).
class TranscriptSelection extends StatefulWidget {
  const new({
    required this.width,
    required this.onReply,
    required this.onSide,
    required this.onPress,
    required this.child,
    super.key,
    this.vim,
    this.clear = EdgeInsets.zero,
  });

  /// Room the toolbar keeps clear at the transcript's edges, where it
  /// waits while the selection is out of view: Jump to latest's at its
  /// foot.
  final EdgeInsets clear;

  /// The transcript's width: a press at its right edge is on the scrollbar.
  final double width;

  /// Takes a reply to the selection; null hides the action.
  final void Function(Reply reply)? onReply;

  /// Opens a side chat about the selection; null hides the action.
  final void Function(String selection)? onSide;

  /// A pointer went down on the transcript (true), or up (false).
  final ValueChanged<bool> onPress;

  /// The transcript's Vim keys; null where it has none (a subagent's
  /// steps, the phone).
  final TranscriptVim? vim;

  final Widget child;

  @override
  State<TranscriptSelection> createState() => _TranscriptSelectionState();
}

class _TranscriptSelectionState extends State<TranscriptSelection> {
  final _area = GlobalKey<SelectionAreaState>();
  final _spot = AreaSpot();
  // A click outside (the composer) takes the focus and clears the
  // selection without reporting it: the toolbar goes with it. An open reply
  // box stays, its quote kept.
  late final FocusNode _areaFocus =
      FocusNode(debugLabel: 'transcript', onKeyEvent: _key)..addListener(() {
        if (!_areaFocus.hasFocus && _at != null && _replyTo == null) {
          _closeToolbar();
        }
      });
  String _selected = '';
  bool _down = false; // a pointer is down on the transcript
  // Pacing holds while a pointer is down, text is selected or the Vim
  // keys' mode is on.
  final _hold = ValueNotifier<bool>(false);
  bool _touch = false; // the last pointer down was a finger (or a pen)
  Rect? _at; // the selection's top and bottom middle, where the toolbar shows
  String? _replyTo; // the selection a reply is being written to
  ReplyAnchor _anchor = ReplyAnchor(); // where the reply box opened
  bool _typed = false; // the open reply box holds text
  final _pointers = <int>{}; // the pointers down on the transcript
  // A touch that went down alone with a reply box open, and where: lifted
  // there, it was a tap (_touchUp).
  ({int pointer, Offset at})? _tap;

  @override
  void initState() {
    super.initState();
    // A character typed with it focused goes to the box (ADR 0121), but R
    // with text selected, which replies.
    typesThrough.add(_areaFocus);
    widget.vim
      ?..attach(focus: _areaFocus, selection: _VimSelection(this))
      ..on.addListener(_vimChanged);
  }

  /// Whether pacing holds: one rule wherever what it reads changes.
  void _holdAgain() => _hold.value = _vimOn || _down || _selected.isNotEmpty;

  @override
  void dispose() {
    widget.vim?.on.removeListener(_vimChanged);
    typesThrough.remove(_areaFocus);
    _hold.dispose();
    _areaFocus.dispose();
    _spot.dispose();
    super.dispose();
  }

  /// A code block's sideways scroll tells nobody where its text went: what
  /// shows of a selection there would sit where it was. Not in the Vim
  /// keys' mode, whose cursor scrolls it and whose selection follows.
  bool _sideways(ScrollUpdateNotification n) {
    if (_vimOn && n.depth > 0 && n.metrics.axis == Axis.horizontal) {
      widget.vim?.scrolled();
    }
    if (!_vimOn &&
        n.depth > 0 &&
        n.metrics.axis == Axis.horizontal &&
        _selected.isNotEmpty &&
        _replyTo == null) {
      _clearSelection();
      if (_at != null) setState(() => _at = null);
    }
    return false;
  }

  // The selection is reported a frame after the pointer goes up: offer the
  // toolbar once both have happened.
  // On touch the selection's own menu offers the actions instead (_menu).
  // With nothing selected, the toolbar goes.
  void _offer() {
    if (_selected.trim().isEmpty) {
      if (_at != null && _replyTo == null) _set(() => _at = null);
      return;
    }
    if (_touch || _down || _at != null) return;
    if (_anchors() case final at?) setState(() => _at = at);
  }

  /// [fn] in a setState, after the frame when the area reports a change
  /// while the tree is being built or laid out (an entry came again).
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

  /// Where the selection is, in the transcript's box ([AreaSpot]).
  Rect? _anchors() {
    final box = context.findRenderObject() as RenderBox?;
    return box == null || !box.hasSize ? null : _spot.rectIn(box);
  }

  /// Opens the reply box on what is selected; with [quote] (the Vim
  /// keys' `r`), on that, placed at the selection as it is now.
  void _openReply([String? quote]) => setState(() {
    _at = _anchors() ?? _at;
    _replyTo = quote ?? _quoted();
    _anchor = ReplyAnchor();
  });

  /// The selection's menu: as the platform's on a mouse, its Copy made
  /// two (selectionMenuItems); on touch, one menu of Copy, Side chat,
  /// Reply and the other form's Copy where the platform draws its own, so
  /// nothing of Nushi's sits under it (iOS's Copy | Select All hid the
  /// toolbar on the phone). Reply is decided as the menu is built: a
  /// touch that closes a box shows its menu before the transcript
  /// rebuilds.
  Widget _menu(SelectableRegionState region, {required VoidCallback? onSide}) {
    final onReply = widget.onReply == null || _replyTo != null
        ? null
        : _openReply;
    if (!_touch || (widget.onSide == null && widget.onReply == null)) {
      return AdaptiveTextSelectionToolbar.buttonItems(
        anchors: region.contextMenuAnchors,
        buttonItems: selectionMenuItems(region, form: _form, text: _text),
      );
    }
    VoidCallback then(VoidCallback run) => () {
      region.hideToolbar();
      run();
    };
    // The other form's Copy last: a phone's narrow menu pages what
    // doesn't fit, and Reply mustn't be the one paged away.
    final [copy, other] = copyMenuItems(region, form: _form, text: _text);
    return AdaptiveTextSelectionToolbar.buttonItems(
      anchors: region.contextMenuAnchors,
      buttonItems: [
        copy,
        if (onSide != null)
          ContextMenuButtonItem(label: 'Side chat', onPressed: then(onSide)),
        if (onReply != null)
          ContextMenuButtonItem(label: 'Reply', onPressed: then(onReply)),
        other,
      ],
    );
  }

  void _closeToolbar() => setState(() {
    _at = _replyTo = null;
    _typed = false;
  });

  /// A press of the mouse starts a new selection, so the last one goes
  /// first: its edges otherwise carry into the new one. Shift extends it,
  /// and one on the scrollbar, at the edge of [TranscriptSelection.width],
  /// starts none. Whether it started one.
  bool _startSelection(PointerDownEvent e) {
    if (e.kind == PointerDeviceKind.mouse &&
        e.buttons == kPrimaryButton &&
        e.localPosition.dx < widget.width - _scrollbarEdge &&
        !HardwareKeyboard.instance.isShiftPressed) {
      _clearSelection();
      return true;
    }
    return false;
  }

  /// The form ⌘C and the menu's Copy copy in, the setting's
  /// ([copySelectionAs]); ⇧⌘C and the second Copy give the other.
  CopyForm get _form => copyForm();

  /// The selection as Markdown, whatever the setting: what Reply quotes
  /// and a side chat gets, since the agent reads a quote as Markdown.
  String _quoted() => _text(CopyForm.markdown);

  /// The selection's text in [form] (selectionText).
  String _text(CopyForm form) {
    final box = _area.currentContext?.findRenderObject();
    final text = box == null ? '' : selectionText(box, form);
    return text.isEmpty ? _selected : text;
  }

  /// The selection's keys: the Vim keys' first, then R replies to it
  /// ([_reply]), ⌘C copies it ([_copy]).
  KeyEventResult _key(FocusNode node, KeyEvent e) {
    if (widget.vim?.key(e) case final r? when r != KeyEventResult.ignored) {
      return r;
    }
    if (_vimOn) return KeyEventResult.ignored;
    return _reply(e) ? KeyEventResult.handled : _copy(node, e);
  }

  /// R, no modifier, with text selected and no reply box open: opens one
  /// on it, as the toolbar's Reply does.
  bool _reply(KeyEvent e) {
    final keys = HardwareKeyboard.instance;
    if (e is KeyUpEvent ||
        e.logicalKey != LogicalKeyboardKey.keyR ||
        keys.isMetaPressed ||
        keys.isControlPressed ||
        keys.isAltPressed ||
        keys.isShiftPressed ||
        widget.onReply == null ||
        _replyTo != null ||
        _selected.trim().isEmpty) {
      return false;
    }
    if (e is KeyDownEvent) _openReply();
    return true;
  }

  /// ⌘C: the selection in the setting's form, not the run-together text
  /// the selection area itself copies; ⇧⌘C in the other (copyKeys).
  /// Control and C too, but on the Mac with the Vim keys on, where it
  /// stops the turn (controlCopies).
  KeyEventResult _copy(FocusNode _, KeyEvent e) => copyKeys(
    e,
    form: _form,
    text: (form) => _selected.isEmpty ? '' : _text(form),
    control: controlCopies,
  );

  void _clearSelection() =>
      _area.currentState?.selectableRegion.clearSelection();

  void _pointerGone() {
    _down = false;
    _holdAgain();
    _offer();
    widget.onPress(false);
  }

  @override
  Widget build(BuildContext context) {
    final onReply = widget.onReply;
    final onSide = widget.onSide;
    // A reply box open (touch keeps one through a new selection) keeps its
    // text and quote: Side chat leaves it, and Reply isn't offered again.
    final side = onSide == null
        ? null
        : () {
            final selected = _quoted();
            if (_replyTo == null) _closeToolbar();
            onSide(selected);
          };
    final reply = onReply == null || _replyTo != null ? null : _openReply;
    return Stack(
      children: [
        // One selection across the transcript, messages included whole; when
        // a drag or double-click leaves text selected, the popover shows where
        // the pointer went up.
        NotificationListener<ScrollUpdateNotification>(
          onNotification: _sideways,
          child: Listener(
            onPointerDown: (e) {
              widget.vim?.pressing = true;
              final starts = _startSelection(e);
              widget.onPress(true);
              final keeps = _touchDown(e);
              setState(() {
                _down = true;
                _touch = e.kind != PointerDeviceKind.mouse;
                // The toolbar stays through a press that starts no
                // selection (on the scrollbar, a Shift-click); the box
                // closes.
                if (!keeps && (_touch || starts || _replyTo != null)) {
                  _at = _replyTo = null;
                  _typed = false;
                }
              });
              _holdAgain();
            },
            onPointerMove: _touchMoved,
            onPointerUp: (e) {
              _pointerGone();
              _touchUp(e);
              _pointerUp(e);
            },
            onPointerCancel: (e) {
              widget.vim?.pressing = false;
              _touchGone(e);
              _pointerGone();
            },
            child: SelectionArea(
              key: _area,
              focusNode: _areaFocus,
              contextMenuBuilder: (context, region) =>
                  _menu(region, onSide: side),
              onSelectionChanged: (c) {
                _selected = c?.plainText ?? '';
                _touchSelected();
                _holdAgain();
                _offer();
              },
              // Directly under the SelectionArea: where the Vim keys send
              // their selection (rootDelegate).
              child: Builder(
                builder: (context) {
                  widget.vim?.area = context;
                  return TypingHold(
                    notifier: widget.vim?.on,
                    child: PacingHold(
                      notifier: _hold,
                      // The toolbar follows the selection as it scrolls.
                      child: NotificationListener(
                        onNotification: _spot.scrolled,
                        child: AreaSpot.scope(_spot, widget.child),
                      ),
                    ),
                  );
                },
              ),
            ),
          ),
        ),
        if (_at case final at? when onReply != null || onSide != null)
          SelectionFloat(
            at: at,
            anchor: _replyTo == null ? null : _anchor,
            spot: _spot,
            clear: widget.clear,
            child: switch (_replyTo) {
              // Its own layer: typing repaints only the box.
              final quote? => RepaintBoundary(
                child: ReplyBox(
                  quote: quote,
                  onReply: _replied,
                  onClose: _closeToolbar,
                  onCancel: _vimOn ? _cancelReply : null,
                  onTyped: (typed) => _typed = typed,
                ),
              ),
              null => SelectionToolbar(onSide: side, onReply: reply),
            },
          ),
      ],
    );
  }
}

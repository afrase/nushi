import 'dart:async';

import 'package:flutter/services.dart';
import 'package:nushi/composer/draft.dart';
import 'package:nushi/composer/held_marks.dart';
import 'package:nushi/composer/type_to_box.dart';
import 'package:nushi/controls/phone_input.dart';
import 'package:nushi/controls/settled.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/keys/composing.dart';
import 'package:nushi/keys/keys.dart';
import 'package:nushi/spelling/spell_check.dart';
import 'package:nushi/theme/theme.dart';
import 'package:nushi/transcript/cards.dart';
import 'package:nushi/transcript/opened_asks.dart';
import 'package:nushi/transcript/questions/question_answered.dart';
import 'package:nushi/transcript/questions/question_form.dart';
import 'package:nushi/transcript/questions/question_parts.dart';
import 'package:nushi/transcript/questions/question_pick_bar.dart';
import 'package:nushi/transcript/questions/question_preview.dart';
import 'package:nushi/transcript/questions/question_tabs.dart';

part 'question_keys.dart';
part 'question_shown.dart';

/// The agent's question form, one question at a time as in Claude Code.
/// Several questions get a tab each (a check once answered) and a last
/// Submit tab that reviews the answers; ←/→ or Tab move between them.
/// A click picks and never sends: Return or Send does (on to the next
/// question, with several). A digit picks too, and with the box empty
/// sends a one-choice question's pick at once (or moves on). ↑/↓ move a
/// one-choice question's pick, from the box as well; a many-choice one's
/// go through its options and the box, Space toggling. A pick shows in a
/// bar under the box ([PickBar]), the box's text going with it; Esc or
/// its × unpicks, and the text is the answer itself. A character typed on
/// the card goes into the box (`docs/chats.md`).
class QuestionCard extends StatefulWidget {
  const new(
    this.item, {
    required this.agent,
    required this.onAnswer,
    required this.draft,
    super.key,
  });

  final Item item;
  final String agent; // its name

  /// The answers so far, kept by the chat (ChatState.answers) so they
  /// outlive the card.
  final QuestionDraft draft;

  /// Sends the answers, or null to decline.
  final Future<void> Function(List<FieldAnswer>? answer) onAnswer;

  @override
  State<QuestionCard> createState() => _QuestionCardState();
}

class _QuestionCardState extends State<QuestionCard> {
  late final QuestionDraft _draft = widget.draft;
  late final _form = QuestionForm(widget.item.fields, _draft);
  Map<String, List<String>> get _picked => _draft.picked; // by field id
  Map<String, TextEditingController> get _text => _draft.text;
  final _focus = FocusNode();
  List<AskedQuestion> get _qs => _form.questions;
  int get _tab => _draft.tab; // the question shown; _qs.length is Submit
  set _tab(int v) => _draft.tab = v;

  /// The option the keys are on, of a many-choice question, or the last one
  /// picked: whose preview shows while nothing is.
  int _at = 0;

  /// Whether ↑/↓ were last to move there, not a finger: a phone shows
  /// where they are only then, having no keys as a rule.
  bool _keyed = false;

  /// The options' rows, by question and option, for the one the keys go to
  /// to be brought in sight ([_QuestionKeys._reveal]).
  final _rows = <(int, int), GlobalKey>{};

  /// Takes the phone's keys' place away, for a finger's touch or as the
  /// keys go elsewhere.
  void _unkey() {
    if (_keyed) setState(() => _keyed = false);
  }

  void _focusMoved() {
    if (!_focus.hasFocus) _unkey();
  }

  /// The focus of the box under the question shown (see [_boxField]).
  late final FocusNode _box = FocusNode()..addListener(_typed);

  /// What each box whose text takes the place of its question's pick
  /// (Field.replaces) listens with, so typing there unmarks the pick.
  final _unpickers = <TextEditingController, VoidCallback>{};

  /// The question shown, or null on the review.
  AskedQuestion? get _shown => _tab < _qs.length ? _qs[_tab] : null;

  /// The box ↑/↓ reach after a many-choice question's options and typing
  /// goes into: the question's "Other" field, or the field itself when it
  /// has no options; null on the review, or for a question without one.
  Field? get _boxField {
    final q = _shown;
    if (q == null) return null;
    return q.other ?? (q.field.options.isEmpty ? q.field : null);
  }

  /// Puts the keys in the box, [typed] after its text and the caret at its
  /// end, as type to write does for the chat's box (`type_to_box.dart`).
  void _toBox([String typed = '']) {
    final c = _text[_boxField!.id]!;
    final text = '${c.text}$typed';
    c.value = TextEditingValue(
      text: text,
      selection: TextSelection.collapsed(offset: text.length),
    );
    _box.requestFocus();
  }

  @override
  void initState() {
    super.initState();
    _focus.addListener(_focusMoved);
    for (final f in widget.item.fields) {
      if (f.options.isEmpty) {
        (_text[f.id] ??= ComposerText()).addListener(_typed);
      }
    }
    for (final q in _qs) {
      if (q.other case final other? when _form.replaces(q)) {
        final c = _text[other.id]!;
        var last = c.text;
        void unpick() {
          // Text typed, not the caret moved nor text deleted (the greyed
          // text backspaced away, or cleared): the answer is the text now
          // (docs/facts/opencode.md).
          if (c.text == last) return;
          final deleted = QuestionForm.deleted(last, c.text);
          last = c.text;
          if (deleted || c.text.trim().isEmpty) return;
          if (_picked[q.field.id]?.isNotEmpty ?? false) {
            setState(() => _picked[q.field.id]!.clear());
          }
        }

        _unpickers[c] = unpick;
        c.addListener(unpick);
      }
    }
    // The agent is waiting on this: take the keyboard, when nothing else
    // has a use for it (see _free).
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (mounted && widget.item.status == 'pending' && _free()) {
        _focus.requestFocus();
      }
    });
  }

  void _typed() => setState(() {});

  /// [change] made, and the card drawn again (for `question_keys.dart`).
  void _redraw(VoidCallback change) => setState(change);

  @override
  void dispose() {
    // The text outlives the card: the chat keeps it.
    for (final c in _text.values) {
      c.removeListener(_typed);
    }
    _unpickers.forEach((c, unpick) => c.removeListener(unpick));
    _focus
      ..removeListener(_focusMoved)
      ..dispose();
    _box
      ..removeListener(_typed)
      ..dispose();
    _sending.dispose();
    super.dispose();
  }

  /// Whether the card may take the keyboard: nothing has it, or an empty
  /// box on the same screen (the composer, waiting; an earlier card's), or
  /// an earlier card itself. Never from text being written (in an earlier
  /// card's box too), a dialog, or anything else that takes keys (a
  /// terminal: Enter or a digit meant for it would answer).
  bool _free() {
    final focus = FocusManager.instance.primaryFocus;
    final at = focus?.context;
    if (focus == null || at == null || focus is FocusScopeNode) return true;
    if (ModalRoute.of(at) != ModalRoute.of(context)) return false;
    final box = at.findAncestorWidgetOfExactType<EditableText>();
    if (box != null) return box.controller.text.isEmpty;
    final card = at.findAncestorStateOfType<_QuestionCardState>();
    // The phone has no EditableText above its browser input. Don't take
    // the keyboard from a reply to an earlier question there either.
    return card != null &&
        (!card._box.hasFocus ||
            (card._text[card._boxField?.id]?.text.isEmpty ?? false));
  }

  bool get _many => _qs.length > 1;

  static bool _choices(AskedQuestion q) =>
      q.field.type == FieldType.FIELD_TYPE_CHOICES;

  void _go(int tab) => setState(() {
    _tab = tab.clamp(0, _many ? _qs.length : 0);
    _at = 0;
    _keyed = false;
  });

  /// Sends once at a time: a double click, or Enter twice, answers once.
  final Runner _sending = Runner();

  Future<void> _send(List<FieldAnswer>? answer) =>
      _sending.run(context, () => widget.onAnswer(answer));

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final item = widget.item;
    // Answered, it settles into its answered lines (SettleCard), which
    // open to every option it offered when it kept them.
    if (item.status != 'pending') {
      if (AnsweredQuestion.opens(item)) {
        return SettleCard(
          state: false,
          decoration: cardBox(t),
          padding: AnsweredQuestion.padding,
          child: AnsweredQuestion(item),
        );
      }
      return SettleCard(
        state: false,
        decoration: cardBox(t),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          spacing: 8,
          children: answeredLines(context, item),
        ),
      );
    }
    final phone = TouchTargets.of(context);
    final asks = item.text.isEmpty ? '${widget.agent} asks' : item.text;
    return SettleCard(
      state: true,
      decoration: waitingBox(context),
      child: Focus(
        focusNode: _focus,
        onKeyEvent: _onKey,
        child: Listener(
          onPointerDown: (_) => _unkey(),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            spacing: phone ? 12 : 8,
            children: [
              if (phone)
                Row(
                  spacing: 8,
                  children: [
                    Expanded(child: CardTitle(asks, icon: Icons.help_outline)),
                    // Of all the questions, so not under the one shown; one
                    // question's is beside its Send ([PickFoot]).
                    if (_many) Settled(came: _came, child: _skip()),
                  ],
                )
              else
                Row(
                  spacing: 8,
                  children: [
                    Icon(Icons.help_outline, size: 15, color: t.accentInk),
                    Expanded(
                      child: Text(
                        asks,
                        style: theme.ui(t.text, weight: FontWeight.w600),
                      ),
                    ),
                    const NeedsYou(),
                    _skip(),
                  ],
                ),
              if (_many)
                QuestionTabs(
                  _form,
                  tab: _tab,
                  onGo: (i) {
                    _go(i);
                    _focus.requestFocus();
                  },
                ),
              if (_tab < _qs.length)
                ..._question(theme, _qs[_tab])
              else
                ..._review(theme),
            ],
          ),
        ),
      ),
    );
  }

  /// Whether it came to a phone's chat already open.
  bool get _came => OpenedAsks.came(context, widget.item.id);

  Widget _skip() => _answer('Skip', () => widget.onAnswer(null));

  /// An answer's button ([primary]: Send or Submit, with Enter's hint):
  /// off while another answer sends, a key's included; the one pressed
  /// holds its tint, and past the wait its label with a spinner beside
  /// it, until its own send ends (ADR 0153).
  Widget _answer(
    String label,
    Future<void> Function()? send, {
    bool primary = false,
  }) => ValueListenableBuilder(
    valueListenable: _sending,
    builder: (context, sending, _) => Button(
      label: label,
      runningLabel: label, // kept, a spinner beside it
      hint: primary ? enterLabel : null,
      kind: primary ? ButtonKind.primary : ButtonKind.secondary,
      onPressed: switch (send) {
        final send? when !sending => () => _sending.run(context, send),
        _ => null,
      },
    ),
  );
}

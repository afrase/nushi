part of 'question_card.dart';

/// What a waiting question card shows under its title and tabs: a
/// question, with its options, box and foot, or the review of them all.
extension _QuestionShown on _QuestionCardState {
  List<Widget> _question(NushiTheme theme, AskedQuestion q) {
    final t = theme.t;
    final f = q.field;
    final picked = _form.picks(q);
    final many = _QuestionCardState._choices(q);
    final answer = _form.answer;
    final phone = TouchTargets.of(context);
    Widget field(Field f, String hint) => HeldMarks(
      _text[f.id],
      child: TextField(
        controller: _text[f.id],
        focusNode: f == _boxField ? _box : null,
        style: theme.ui(_form.dropped(f) ? t.textMuted : t.text),
        onSubmitted: (_) {
          _submit();
          _focus.requestFocus();
        },
        decoration: InputDecoration(
          hintText: hint,
          prefixText: _form.dropped(f) ? 'Not sent: ' : null,
          prefixStyle: theme.ui(t.textMuted),
          filled: true,
          fillColor: t.base,
        ),
      ),
    );
    final about = f.description.isEmpty ? f.title : f.description;
    // The pick quoted under the box, its text going along with it; with
    // one question the bar keeps its room unpicked, so Send never moves.
    final bar = _form.quotes(q)
        ? PickBar(
            label: PickBar.says([
              for (final id in picked)
                f.options.firstWhere((o) => o.id == id).name,
            ]),
            noted: _form.written(q),
            onClear: () {
              _unpick();
              _focus.requestFocus();
            },
          )
        : null;
    final options = [
      for (final (n, o) in f.options.indexed)
        QuestionOption(
          o,
          key: _rows[(_tab, n)] ??= GlobalKey(),
          digit: n < 9 ? '${n + 1}' : null,
          many: many,
          picked: picked.contains(o.id),
          at:
              (many ? n == _at && (_keyed || !phone) : picked.contains(o.id)) &&
              !_box.hasFocus,
          // One choice made: the rest stand back, as Claude's card has it.
          dimmed:
              _form.dims(q) ||
              (!many && picked.isNotEmpty && !picked.contains(o.id)),
          onTap: () {
            _pick(n, toggle: true);
            _focus.requestFocus();
          },
        ),
    ];
    return [
      if (about.isNotEmpty)
        Text(
          about,
          style: phone
              ? theme.ui(t.text, size: 15, weight: FontWeight.w600)
              : theme.ui(t.text),
        ),
      if (OptionsAndPreview.shows(f.options))
        OptionsAndPreview(
          rows: options,
          options: f.options,
          at: many || picked.isEmpty
              ? f.options[_at]
              : f.options.firstWhere((o) => o.id == picked.first),
        )
      else
        ...options,
      // Its title, where no line above says it (a server's form).
      if (f.options.isEmpty)
        field(
          f,
          _many || f.title.isEmpty || f.description.isEmpty
              ? 'Type your answer…'
              : f.title,
        ),
      if (q.other case final other?)
        field(other, switch ((_form.replaces(q), picked.length)) {
          (true, > 0) => 'Type your own answer in place of your pick…',
          (true, _) => 'Type your own answer…',
          (_, 1) => 'Add context for this pick…',
          (_, > 1) => 'Add context for these picks…',
          _ => '${other.title}…',
        }),
      if (!_many)
        PickFoot(
          bar: bar,
          shown: picked.isNotEmpty,
          skip: phone ? _skip() : null,
          came: _came,
          written: _form.written(q),
          send: _answer(
            'Send',
            answer.isEmpty ? null : () => widget.onAnswer(answer),
            primary: true,
          ),
        )
      else if (bar != null && picked.isNotEmpty)
        bar,
    ];
  }

  List<Widget> _review(NushiTheme theme) {
    final submit = _answer(
      'Submit',
      _form.answer.isEmpty ? null : () => widget.onAnswer(_form.answer),
      primary: true,
    );
    return [
      for (final q in _qs) reviewLine(theme, q.field.title, _form.answered(q)),
      if (TouchTargets.of(context))
        PhoneFoot([submit], came: _came)
      else
        submit,
    ];
  }
}

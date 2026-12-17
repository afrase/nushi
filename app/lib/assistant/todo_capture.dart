import 'dart:async';

import 'package:connectrpc/connect.dart' as connect;
import 'package:nushi/assistant/todo_entry.dart' show TodoList;
import 'package:nushi/assistant/todo_watch.dart';
import 'package:nushi/controls/loading.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/daemon.dart' show TodoAdded;
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/theme/theme.dart';

/// The To do page's box at its top: one line, "Add to your list". Enter
/// with text adds it (AddTodo); while that runs a small spinner takes the
/// key hint's place and the text stays; then the box empties and keeps
/// the focus. Text already on the list stays in the box, with "Already on
/// your list." and Show under it. An add that wrote nothing (the home
/// held, or TODO.md changing under the write each time) keeps the text
/// too, and a toast says it wasn't added. Enter on nothing does nothing.
class TodoCapture extends StatefulWidget {
  const new({
    required this.watch,
    required this.onAdded,
    required this.onShow,
    super.key,
    this.focus,
  });

  final TodoWatch watch;

  /// An item was added: the answer's `index` is its line.
  final ValueChanged<TodoAdded> onAdded;

  /// Show pressed, with the line of the open item that has the text typed.
  final ValueChanged<int> onShow;

  /// The box's focus, for the page's keys.
  final FocusNode? focus;

  @override
  State<TodoCapture> createState() => _TodoCaptureState();
}

class _TodoCaptureState extends State<TodoCapture> {
  final _text = TextEditingController();
  late final FocusNode _focus =
      widget.focus ?? FocusNode(debugLabel: 'todo capture');
  bool _busy = false;

  /// The line of the open item the typed text matches; null for none.
  int? _same;

  @override
  void initState() {
    super.initState();
    _text.addListener(_typed);
  }

  @override
  void dispose() {
    _text.dispose();
    if (widget.focus == null) _focus.dispose();
    super.dispose();
  }

  /// A change to the text takes away the duplicate's line.
  void _typed() {
    if (_same != null && !_busy) setState(() => _same = null);
  }

  Future<void> _add() async {
    final text = _text.text.trim();
    if (text.isEmpty || _busy) return;
    setState(() => _busy = true);
    try {
      final a = await widget.watch.add(text);
      if (!mounted) return;
      if (a.duplicate) {
        setState(() => _same = a.index);
      } else if (a.undo.isEmpty) {
        // Nothing was written: an add written has its Undo.
        showToast(
          Toasts.maybeOf(context),
          notAddedWords(a.list),
          replace: true,
        );
      } else {
        _text.clear();
        widget.onAdded(a);
      }
    } on connect.ConnectException catch (e) {
      if (mounted) showFailure(Toasts.maybeOf(context), e.message);
    } finally {
      if (mounted) {
        setState(() => _busy = false);
        _focus.requestFocus();
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final same = _same;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        SizedBox(
          height: 34,
          child: TextField(
            key: const ValueKey('todo-capture'),
            controller: _text,
            focusNode: _focus,
            style: theme.ui(t.text),
            // Enter adds (not while an input method composes), and the
            // focus stays for the next.
            onSubmitted: (_) => unawaited(_add()),
            onEditingComplete: () {},
            decoration: InputDecoration(
              isDense: true,
              hintText: 'Add to your list',
              prefixIcon: Icon(Icons.add, size: 16, color: t.textMuted),
              prefixIconConstraints: const BoxConstraints(minWidth: 34),
              suffixIcon: Padding(
                padding: const EdgeInsets.only(right: 10),
                child: Stack(
                  alignment: Alignment.centerRight,
                  children: [
                    Visibility.maintain(
                      visible: !_busy,
                      child: Text(
                        'Enter adds',
                        style: theme.code(t.hint, size: 11),
                      ),
                    ),
                    if (_busy) const BusySpinner(),
                  ],
                ),
              ),
              suffixIconConstraints: const BoxConstraints(),
            ),
          ),
        ),
        if (same != null)
          Padding(
            padding: const EdgeInsets.fromLTRB(4, 6, 0, 0),
            child: Row(
              spacing: 8,
              children: [
                Text('Already on your list.', style: theme.ui(t.textSecondary)),
                LinkText(
                  'Show',
                  tooltip: 'Show it in the list',
                  onTap: () => widget.onShow(same),
                ),
              ],
            ),
          ),
      ],
    );
  }
}

/// Why an add wrote nothing, given the list it answered: the home is
/// held, or the list kept changing under the write.
String notAddedWords(TodoList list) => list.problem.isNotEmpty
    ? "The assistant's home is moving, so it wasn't added."
    : "The list changed meanwhile, so it wasn't added. Enter tries again.";

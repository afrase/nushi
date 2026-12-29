import 'package:nushi/completion/completion_controller.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/keys/composing.dart';

/// Flutter text fields don't publish the caret rectangle as sumi does.
/// Follow it after layout, including a line wrap or an ancestor scroll.
/// Waiting for the next frame doesn't request one. Stop when the menu goes.
abstract class TextFieldCompletions<T extends CompletionChoice>
    extends CompletionController<T> {
  new(this.focus);

  final FocusNode focus;
  TextEditingController get text;

  @override
  bool get enabled => focus.hasFocus && !composingNow(text);

  @override
  final ValueNotifier<Rect?> caretRect = ValueNotifier<Rect?>(null);

  @override
  Rect? globalRectOfCaret() {
    final box = focus.context
        ?.findAncestorStateOfType<EditableTextState>()
        ?.renderEditable;
    if (box == null ||
        !box.attached ||
        !box.hasSize ||
        !text.selection.isValid) {
      return null;
    }
    final rect = box.getLocalRectForCaret(text.selection.extent);
    if (!rect.overlaps(Offset.zero & box.size)) return null;
    return rect.shift(box.localToGlobal(Offset.zero));
  }

  @override
  void present(List<CompletionMatch<T>> rows, {bool restart = false}) {
    final previous = session;
    super.present(rows, restart: restart);
    if (session != previous) _follow(session);
  }

  void _follow(int opening) {
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (!hasListeners || !isOpen || opening != session) return;
      caretRect.value = globalRectOfCaret();
      _follow(opening);
    });
  }

  @override
  void dispose() {
    caretRect.dispose();
    super.dispose();
  }
}

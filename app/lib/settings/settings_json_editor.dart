import 'dart:async';

import 'package:nushi/controls/transcript_find.dart' show FindBar;
import 'package:nushi/editor/go_to_line.dart';
import 'package:nushi/editor/source_menu.dart';
import 'package:nushi/editor/sumi_find.dart';
import 'package:nushi/editor/sumi_keys.dart';
import 'package:nushi/editor/sumi_menu.dart';
import 'package:nushi/editor/sumi_theme.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/preview/preview_find.dart' show FindInSlot;
import 'package:nushi/settings/json_completion_list.dart';
import 'package:nushi/settings/json_completions.dart';
import 'package:nushi/settings/settings.dart' show showWhitespace;
import 'package:nushi/theme/theme.dart';
import 'package:sumi/sumi.dart';

/// The settings file's text, or Default settings', in sumi as the Files
/// pane's editor has it (`CodeTextView`): its right-click menu (Cut,
/// Copy, Paste, Copy path, Find…, Fold all, Show in Finder, Open in your
/// editor; [menu]), ⌘F's find bar over it (a `FindSlotScope` above it
/// holds the find), ⌃G's Go to line and Files › Show whitespace; with
/// [complete] (the file, not Default settings) the completion list of
/// setting names and values as VS Code's ([JsonCompletions]). Esc closes
/// the list or the menu when open, else does [onEscape] (Settings shut).
class SettingsJsonEditor extends StatefulWidget {
  const new({
    required this.controller,
    required this.menu,
    required this.label,
    required this.onEscape,
    super.key,
    this.focusNode,
    this.complete = false,
  });

  final CodeTextController controller;
  final SourceActions menu;

  /// What a screen reader calls it.
  final String label;
  final VoidCallback onEscape;
  final FocusNode? focusNode;

  /// Whether names and values are offered as they're typed (needs
  /// [focusNode]).
  final bool complete;

  @override
  State<SettingsJsonEditor> createState() => _SettingsJsonEditorState();
}

class _SettingsJsonEditorState extends State<SettingsJsonEditor>
    with FindInSlot<SettingsJsonEditor>, CodeFind<SettingsJsonEditor> {
  @override
  CodeTextController get findIn => widget.controller;

  JsonCompletions? _completions;

  @override
  void initState() {
    super.initState();
    widget.controller.updates.addListener(_updated);
    _makeCompletions();
  }

  @override
  void didUpdateWidget(SettingsJsonEditor old) {
    super.didUpdateWidget(old);
    if (identical(old.controller, widget.controller) &&
        old.complete == widget.complete) {
      return;
    }
    old.controller.updates.removeListener(_updated);
    widget.controller.updates.addListener(_updated);
    findTextChanged(null);
    _makeCompletions();
  }

  @override
  void dispose() {
    widget.controller.updates.removeListener(_updated);
    _completions?.dispose();
    super.dispose();
  }

  void _makeCompletions() {
    _completions?.dispose();
    _completions = widget.complete && widget.focusNode != null
        ? JsonCompletions(widget.controller)
        : null;
  }

  /// An edit or a re-read: the find looks again from its first line.
  void _updated() {
    final u = widget.controller.updates.value;
    if (u != null && u.docChanged) findTextChanged(u.firstLine);
  }

  void _escape(BuildContext context) {
    if (!CodeTextMenu.closeAbove(context)) widget.onEscape();
  }

  Widget _code(
    BuildContext context,
    void Function(CodeTap tap) onSecondaryTap,
  ) => ListenableBuilder(
    listenable: Listenable.merge([showWhitespace, roomAbove]),
    builder: (context, _) {
      const pad = EdgeInsets.fromLTRB(4, 10, 12, 10);
      final completions = _completions;
      final code = CodeText(
        controller: widget.controller,
        theme: codeTextTheme(context),
        whitespace: showWhitespace.value,
        padding: roomAbove.value
            ? pad.copyWith(top: pad.top + FindBar.height)
            : pad,
        marks: findMarks,
        focusNode: widget.focusNode,
        keys: codeTextKeys(first: completions?.wants),
        onEscape: () => _escape(context),
        onGoToLine: () => unawaited(goToLine(context, widget.controller)),
        onSecondaryTap: onSecondaryTap,
        scrollbarBuilder: (context, controller, axis, child) => MacScrollbar(
          controller: controller,
          notificationPredicate: (n) => n.metrics.axis == axis,
          child: child,
        ),
        semanticsLabel: widget.label,
      );
      return completions == null
          ? code
          : JsonCompletionFloat(
              completions: completions,
              focusNode: widget.focusNode!,
              child: code,
            );
    },
  );

  @override
  Widget build(BuildContext context) => findFrame(
    CodeTextMenu(
      controller: widget.controller,
      actions: widget.menu,
      onFind: find?.open,
      builder: _code,
    ),
  );
}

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
import 'package:nushi/settings/settings.dart' show showWhitespace;
import 'package:nushi/theme/theme.dart';
import 'package:sumi/sumi.dart';

/// The settings file's text, or Default settings', in sumi as the Files
/// pane's editor has it (`CodeTextView`): its right-click menu (Cut,
/// Copy, Paste, Copy path, Find…, Fold all, Show in Finder, Open in your
/// editor; [menu]), ⌘F's find bar over it (a `FindSlotScope` above it
/// holds the find), ⌃G's Go to line and Files › Show whitespace. Esc
/// closes the menu when open, else does [onEscape] (Settings shut).
class SettingsJsonEditor extends StatefulWidget {
  const new({
    required this.controller,
    required this.menu,
    required this.label,
    required this.onEscape,
    super.key,
    this.focusNode,
  });

  final CodeTextController controller;
  final SourceActions menu;

  /// What a screen reader calls it.
  final String label;
  final VoidCallback onEscape;
  final FocusNode? focusNode;

  @override
  State<SettingsJsonEditor> createState() => _SettingsJsonEditorState();
}

class _SettingsJsonEditorState extends State<SettingsJsonEditor>
    with FindInSlot<SettingsJsonEditor>, CodeFind<SettingsJsonEditor> {
  @override
  CodeTextController get findIn => widget.controller;

  @override
  void initState() {
    super.initState();
    widget.controller.updates.addListener(_updated);
  }

  @override
  void didUpdateWidget(SettingsJsonEditor old) {
    super.didUpdateWidget(old);
    if (identical(old.controller, widget.controller)) return;
    old.controller.updates.removeListener(_updated);
    widget.controller.updates.addListener(_updated);
    findTextChanged(null);
  }

  @override
  void dispose() {
    widget.controller.updates.removeListener(_updated);
    super.dispose();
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
      return CodeText(
        controller: widget.controller,
        theme: codeTextTheme(context),
        whitespace: showWhitespace.value,
        padding: roomAbove.value
            ? pad.copyWith(top: pad.top + FindBar.height)
            : pad,
        marks: findMarks,
        focusNode: widget.focusNode,
        keys: codeTextKeys(),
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

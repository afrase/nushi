import 'dart:async';

import 'package:nushi/actions/acts.dart' show saveKey;
import 'package:nushi/actions/run_action.dart';
import 'package:nushi/controls/loading.dart';
import 'package:nushi/controls/menu.dart';
import 'package:nushi/controls/plain_tabs.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/editor/source_menu.dart';
import 'package:nushi/editor/syntax_spans.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/keys/keys.dart' show keyLabel;
import 'package:nushi/keys/keys_in_file.dart';
import 'package:nushi/native/conventions.dart';
import 'package:nushi/native/native.dart';
import 'package:nushi/preview/preview_find.dart' show FindSlot, FindSlotScope;
import 'package:nushi/settings/setting_info.dart';
import 'package:nushi/settings/settings.dart'
    show shortcutKeys, vimBindings, vimKeys;
import 'package:nushi/settings/settings_json.dart';
import 'package:nushi/settings/settings_json_editor.dart';
import 'package:nushi/settings/settings_json_leave.dart';
import 'package:nushi/settings/settings_json_problems.dart';
import 'package:nushi/settings/settings_rows.dart';
import 'package:nushi/theme/theme.dart';
import 'package:sumi/sumi.dart';

/// The tabs over the settings file's editor, as VS Code's editor tabs:
/// the file, and its read-only Default settings.
enum _Tab { file, defaults }

/// The settings file in Settings (ADR 0166), as VS Code's Open Settings
/// (JSON): its text in Nushi's code editor, saved whole with ⌘S or Save,
/// Unsaved beside the title while it differs from the file, the file's
/// problems under it, and Default settings, every setting at its default
/// with what it does, read-only, from which a line can be copied. A
/// change of the file from elsewhere is taken in while nothing is
/// unsaved, else a bar says it changed on disk, with Compare, Overwrite
/// file and Discard my edits, as the Files pane's editor does. Leaving it
/// with unsaved edits asks first ([Daemon.settingsLeave]). A file not
/// made yet is made as the view opens, as VS Code makes it; one that
/// can't be read says why.
class SettingsJsonView extends StatefulWidget {
  const new({required this.daemon, super.key});

  final Daemon daemon;

  @override
  State<SettingsJsonView> createState() => _SettingsJsonViewState();
}

class _SettingsJsonViewState extends State<SettingsJsonView> {
  late final SettingsJson _json = widget.daemon.settingsFile.json;
  final _editorFocus = FocusNode(debugLabel: 'settings.json');
  CodeTextController? _defaults;
  _Tab _tab = _Tab.file;

  /// The key last shown ([SettingsAt.key]), so a rebuild doesn't go back.
  Object? _shown;

  /// One press of Save and ⌘S.
  final Object _saveGuard = Object();

  /// Where the editor showing puts its find (⌘F).
  final FindSlot _findSlot = FindSlot();

  Daemon get daemon => widget.daemon;

  @override
  void initState() {
    super.initState();
    daemon.settingsFile.jsonShows = true;
    daemon.settingsLeave = _leave;
    _json.addListener(_changed);
    unawaited(_json.open().catchError((Object _) {}));
    WidgetsBinding.instance.addPostFrameCallback((_) => _toKey());
  }

  @override
  void dispose() {
    _json
      ..removeListener(_changed)
      ..close();
    if (daemon.settingsLeave == _leave) daemon.settingsLeave = null;
    daemon.settingsFile.jsonShows = false;
    _editorFocus.dispose();
    _defaults?.dispose();
    super.dispose();
  }

  void _changed() {
    if (!mounted) return;
    setState(() {});
    _toKey();
  }

  /// Puts the caret on the setting Settings was opened at (a row's Show in
  /// settings.json), once the text is in.
  void _toKey() {
    final at = daemon.settingsOpen;
    final c = _json.controller;
    if (!mounted || at?.key == null || identical(at, _shown) || c == null) {
      return;
    }
    _shown = at;
    final place = keyPlace(_json.text, at!.key!);
    if (place == null) return;
    setState(() => _tab = _Tab.file);
    c.goTo(place.line, column: place.column);
    _editorFocus.requestFocus();
  }

  /// Asked before the view is left by the user's hand.
  Future<bool> _leave() => askToLeave(context, _json);

  Future<void> _save() => _json.save();

  void _saveByKey() =>
      PressPlace.of(context)
          .run(_save, guard: _saveGuard, running: 'Saving settings.json…');

  /// Goes to [line] (from 1) of the file: a problem's.
  void _toLine(int line) {
    final c = _json.controller;
    if (c == null) return;
    setState(() => _tab = _Tab.file);
    c.goTo(line - 1);
    _editorFocus.requestFocus();
  }

  CodeTextController get _defaultsController =>
      _defaults ??= CodeTextController(
        defaultSettingsText(notes: keyDefaultsLines()),
        readOnly: true,
        tabSize: 2,
        language: 'json',
        syntax: nushiSyntax,
      );

  @override
  Widget build(BuildContext context) {
    final unsaved = _json.unsaved;
    return CallbackShortcuts(
      bindings: {saveKey: _saveByKey},
      child: SettingsPage(
        title: 'settings.json',
        titleNote: switch ((unsaved, _json.missing)) {
          (true, _) => const NotePill(
            'Unsaved',
            key: ValueKey('settings-json-unsaved'),
            tone: NoteTone.needs,
            icon: Icons.circle,
          ),
          // No file yet: the first save makes it.
          (false, true) => const NotePill(
            'Not made yet',
            key: ValueKey('settings-json-missing'),
            tip: 'Save makes the file',
          ),
          _ => null,
        },
        fill: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            _bar(),
            const SizedBox(height: 8),
            Expanded(child: _box(context)),
            if (_tab == _Tab.file && _json.state == SettingsJsonState.ready)
              // The file's problems with the keys' the app tells, which
              // follow the choices as the page has them.
              ListenableBuilder(
                listenable: Listenable.merge([
                  daemon.settingsFile,
                  shortcutKeys,
                  vimBindings,
                  vimKeys,
                ]),
                builder: (context, _) => SettingsJsonProblems(
                  problems: switch (daemon.settingsFile.value) {
                    null => const [],
                    final f => withKeyProblems(f, _json.savedText),
                  },
                  asSaved: unsaved || _json.changedOnDisk,
                  onLine: _toLine,
                ),
              ),
          ],
        ),
      ),
    );
  }

  /// The tabs, and at their right Open in… and Save: always there, so
  /// nothing moves. Narrower than [_roomForKey] (a window about 720 wide),
  /// Save's ⌘S goes to its tooltip, so the tabs keep their room.
  Widget _bar() => SizedBox(
    height: 30,
    child: LayoutBuilder(
      builder: (context, box) {
        final key = box.maxWidth >= _roomForKey;
        return Row(
          spacing: 8,
          children: [
            Expanded(
              child: Align(
                alignment: Alignment.centerLeft,
                child: PlainTabs<_Tab>(
                  key: const ValueKey('settings-json-tabs'),
                  value: _tab,
                  tabs: const [
                    (_Tab.file, 'settings.json'),
                    (_Tab.defaults, 'Default settings'),
                  ],
                  onChanged: (t) => setState(() => _tab = t),
                ),
              ),
            ),
            _openIn(),
            Button(
              key: const ValueKey('settings-json-save'),
              label: 'Save',
              runningLabel: 'Saving…',
              roomFor: const ['Save', 'Saving…'],
              hint: key ? keyLabel(saveKey) : null,
              tooltip: key ? '' : withKey('Save', keyLabel(saveKey)),
              guard: _saveGuard,
              kind: _json.canSave ? ButtonKind.primary : ButtonKind.secondary,
              onPressed: _json.canSave ? _save : null,
            ),
          ],
        );
      },
    ),
  );

  /// The bar's least width that holds Save's key beside the tabs.
  static const _roomForKey = 380.0;

  /// Open in…: the file in the user's own editor, where a save applies at
  /// once, or in Finder, to copy it to another computer or link it from
  /// dotfiles (a file not made yet is made first, empty). An icon, so the
  /// bar holds it beside the tabs and Save in a narrow window; the
  /// editor's right-click menu doesn't repeat it.
  Widget _openIn() {
    final link = daemon.settingsFile;
    return MenuIcon(
      Icons.open_in_new,
      key: const ValueKey('settings-file-open-in'),
      tooltip: 'Open in…',
      entries: [
        MenuEntry(
          'Your editor',
          detail: 'settings.json',
          icon: Icons.edit_note,
          running: '',
          onPick: () => link.made().then(native.desktop.openAsText),
        ),
        MenuEntry(
          conventions.reveal,
          icon: Icons.folder_open_outlined,
          running: '',
          onPick: () => link.made().then(native.desktop.reveal),
        ),
      ],
    );
  }

  /// The editor's box, on code's fill: the file, Default settings, or a
  /// state in their place.
  Widget _box(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final inside = switch ((_tab, _json.state)) {
      (_Tab.defaults, _) => _code(context, _defaultsController, own: false),
      (_, SettingsJsonState.ready) => _code(
        context,
        _json.controller!,
        own: true,
      ),
      (_, SettingsJsonState.loading) => const Center(
        // design: the file's first read, not Save's wait
        child: BusyWords.later('Reading settings.json…'),
      ),
      (_, SettingsJsonState.unreadable) => _Unreadable(
        why: _json.unreadable,
        path: daemon.settingsFile.value?.path ?? '',
        onRetry: _json.retry,
      ),
      (_, SettingsJsonState.failed) => Center(
        child: Column(
          mainAxisSize: MainAxisSize.min,
          spacing: 10,
          children: [
            Text(
              "settings.json couldn't be read.",
              style: theme.ui(t.textMuted),
            ),
            Button(label: 'Try again', onPressed: _json.retry),
          ],
        ),
      ),
    };
    return FindSlotScope(
      slot: _findSlot,
      child: Container(
        key: const ValueKey('settings-json-box'),
        clipBehavior: Clip.antiAlias,
        decoration: BoxDecoration(
          color: t.codeBlock,
          borderRadius: BorderRadius.circular(NushiTheme.card),
        ),
        // The file's bar over its text, as the Files pane's editor has it.
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            if (_tab == _Tab.file && _json.changedOnDisk)
              ChangedOnDiskBar(json: _json),
            Expanded(child: inside),
          ],
        ),
      ),
    );
  }

  /// The file's editor, or Default settings', as the Files pane's: its
  /// right-click menu, find and Go to line. Its menu's Show in Finder and
  /// Open in your editor are the bar's Open in… here.
  Widget _code(
    BuildContext context,
    CodeTextController c, {
    required bool own,
  }) {
    final path = own ? daemon.settingsFile.value?.path ?? '' : '';
    return SettingsJsonEditor(
      key: ValueKey(own ? 'settings-json-editor' : 'settings-json-defaults'),
      controller: c,
      focusNode: own ? _editorFocus : null,
      complete: own,
      label: own ? 'settings.json' : 'Default settings',
      menu: SourceActions(
        folder: '',
        path: path,
        onQuote: null,
        onReveal: null,
        onOpen: null,
      ),
      // Esc shuts Settings from the editor too, as from anywhere in it,
      // once its menu is shut.
      onEscape: daemon.closeSettings,
    );
  }
}

/// The file can't be read at all (a folder in its place, no
/// permission): why, Show in Finder to fix it there, and Try again; it
/// is read again by itself once the daemon sees it can be.
class _Unreadable extends StatelessWidget {
  const new({required this.why, required this.path, required this.onRetry});

  final String why;
  final String path;
  final Future<void> Function() onRetry;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    return Center(
      child: Padding(
        padding: const EdgeInsets.all(24),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          spacing: 8,
          children: [
            Icon(Icons.error_outline, size: 22, color: t.crashed),
            Text(
              "settings.json can't be read: $why.",
              textAlign: TextAlign.center,
              style: theme.ui(t.text),
            ),
            Text(
              'The last good settings are used until it can.',
              textAlign: TextAlign.center,
              style: theme.ui(t.textMuted, size: 12),
            ),
            const SizedBox(height: 4),
            Wrap(
              spacing: 8,
              runSpacing: 8,
              alignment: WrapAlignment.center,
              children: [
                if (path.isNotEmpty)
                  Button(
                    key: const ValueKey('settings-json-reveal'),
                    label: conventions.reveal,
                    icon: Icons.folder_open_outlined,
                    onPressed: () => native.desktop.reveal(path),
                  ),
                Button(
                  key: const ValueKey('settings-json-retry'),
                  label: 'Try again',
                  runningLabel: 'Reading…',
                  onPressed: onRetry,
                ),
              ],
            ),
          ],
        ),
      ),
    );
  }
}

/// Where [key] is set in [text]: the line (from 0) that starts with it
/// quoted, then a colon, and the column of its quote; null when no line
/// does.
({int line, int column})? keyPlace(String text, String key) {
  final at = RegExp(
    '^([ \\t]*)"${RegExp.escape(key)}"[ \\t]*:',
    multiLine: true,
  ).firstMatch(text);
  if (at == null) return null;
  final before = text.substring(0, at.start);
  return (line: '\n'.allMatches(before).length, column: at[1]!.length);
}

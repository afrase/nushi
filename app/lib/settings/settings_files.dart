import 'package:nushi/controls/controls.dart';
import 'package:nushi/files/view_options.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/settings/settings.dart';
import 'package:nushi/settings/settings_rows.dart';

// Settings › Appearance's Files and Changes groups: the Files pane's
// editor and view options, and how changes show. Each option is also the
// pane's ⋯ (view_options.dart) or the Changes bar's button; both change
// the one pref, so they stay in step.

/// The Files pane: whether a file opened for editing gets Nushi's own code
/// editor (spec C.1.6, ADR 0096; on at first, and nothing is stored until
/// the switch is pressed, so the default reaches everyone who never
/// pressed it; a file already open keeps its editor until its tab
/// closes), then the pane's ⋯'s options that are kept for every chat:
/// its tree's side, Preview tabs, and how a source shows.
class FilesGroup extends StatelessWidget {
  const new({super.key});

  @override
  Widget build(BuildContext context) => SettingsGroup(
    title: 'Files',
    children: [
      ValueListenableBuilder(
        valueListenable: newCodeEditor,
        builder: (context, on, _) => SettingsRow(
          'New code editor',
          setting: 'files.newCodeEditor',
          description:
              'Edit files in Nushi’s own editor. Turned off, files opened '
              'after that use the old editor.',
          control: SettingsSwitch(
            key: const ValueKey('new-code-editor'),
            value: on ?? newEditorDefault,
            onChanged: (v) => newCodeEditor.value = v,
          ),
        ),
      ),
      _ChoiceRow(
        treeSideChoice,
        setting: 'files.treePosition',
        description: 'Automatic keeps it away from the chat.',
        // Narrow, its three segments go under the label, which then
        // keeps its Changed beside it rather than on a line of its own.
        stackBelow: 440,
      ),
      PrefSwitchRow(
        previewTabsOption.label,
        previewTabs,
        setting: 'files.previewTabs',
        description:
            'A file opened from the tree takes the last one’s tab '
            'until you keep it.',
      ),
      _ChoiceRow(
        tabSizeChoice,
        setting: 'files.tabSize',
        description: 'Columns between tab stops.',
      ),
      PrefSwitchRow(
        indentGuidesOption.label,
        indentGuides,
        setting: 'files.indentGuides',
        description: 'A faint line down each indent level.',
      ),
      PrefSwitchRow(
        scrollPastEndOption.label,
        scrollPastEnd,
        setting: 'files.scrollPastEnd',
        description: 'Scroll on until the last line is at the top.',
      ),
    ],
  );
}

/// How changes show, in the Changes view and a pull request's: diffs side
/// by side or unified (ADR 0107), and the changed files as a tree or a
/// list. The Changes bar's two buttons set the same.
class ChangesGroup extends StatelessWidget {
  const new({super.key});

  @override
  Widget build(BuildContext context) => SettingsGroup(
    title: 'Changes',
    children: [
      _SegmentsRow(
        'Diffs',
        diffUnified,
        setting: 'changes.unifiedDiffs',
        segments: const [(false, 'Side by side'), (true, 'Unified')],
        description: 'A narrow pane shows one column either way.',
      ),
      _SegmentsRow(
        'Changed files',
        changesFlat,
        setting: 'changes.flatList',
        segments: const [(false, 'Tree'), (true, 'List')],
      ),
    ],
  );
}

/// A row whose segments show a [ViewChoice]'s value and set it, in its
/// names.
class _ChoiceRow<T> extends StatelessWidget {
  const new(
    this.choice, {
    required this.setting,
    this.description,
    this.stackBelow,
  });

  final ViewChoice<T> choice;
  final String setting;
  final String? description;

  /// [SettingsRow.stackBelow].
  final double? stackBelow;

  @override
  Widget build(BuildContext context) => _SegmentsRow<T>(
    choice.label,
    choice.pref,
    setting: setting,
    description: description,
    stackBelow: stackBelow,
    segments: [for (final (v, name, _, _) in choice.values) (v, name)],
  );
}

/// A row whose segments show [pref] and set it.
class _SegmentsRow<T> extends StatelessWidget {
  const new(
    this.label,
    this.pref, {
    required this.setting,
    required this.segments,
    this.description,
    this.stackBelow,
  });

  final String label;
  final ValueNotifier<T> pref;
  final String setting;
  final List<(T, String)> segments;
  final String? description;

  /// [SettingsRow.stackBelow].
  final double? stackBelow;

  @override
  Widget build(BuildContext context) => ValueListenableBuilder(
    valueListenable: pref,
    builder: (context, value, _) => SettingsRow(
      label,
      setting: setting,
      description: description,
      stackBelow: stackBelow,
      control: Segmented<T>(
        key: ValueKey('setting-segments $setting'),
        value: value,
        onCard: true,
        segments: segments,
        onChanged: (v) => pref.value = v,
      ),
    ),
  );
}

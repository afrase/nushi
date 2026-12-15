import 'dart:convert';

import 'package:flutter/services.dart';
import 'package:nushi/controls/menu.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart' show SettingsFile;
import 'package:nushi/settings/setting_info.dart';
import 'package:nushi/settings/settings_file.dart';

// A row's tie to the settings file (ADR 0166), the same on every row
// that is a setting, whatever draws it (SettingsRow, PrefSwitchRow, a
// group that is one setting: the theme picker, What reply cards ask): a
// Changed pill while the value in force differs from its default (VS
// Code's coloured bar, which Nushi's no-stripe rule makes a pill), and
// a ⋯ of its own, as VS Code's gear: Reset setting, Show in
// settings.json, Copy setting ID, Copy setting as JSON; the same menu on
// a right-click of the row.

/// Whether the file sets [id] to a value other than its default: the
/// value in force (the last good read's) against the list's default.
bool settingChanged(SettingsFile? file, String id) {
  final text = file?.values[id];
  final info = settingInfo(id);
  if (text == null || info == null) return false;
  final value = jsonOrNull(text);
  return value != null && !sameJson(value, info.defaultValue);
}

/// Whether the file has a line for [id], a value it can't take included:
/// Show in settings.json has somewhere to go.
bool settingWritten(SettingsFile? file, String id) =>
    file != null &&
    (file.values.containsKey(id) || file.problems.any((p) => p.key == id));

/// [id]'s value in force as JSON: the file's, else its default.
String _inForce(SettingsFile? file, String id) =>
    file?.values[id] ?? settingInfo(id)?.defaultJson ?? 'null';

/// The ⋯ menu of setting [id], on [link]'s file.
List<MenuEntry> settingMenu(
  BuildContext context,
  SettingsFileLink link,
  String id,
) {
  final file = link.value;
  final toasts = Toasts.maybeOf(context);
  Future<void> copy(String text) async {
    await Clipboard.setData(ClipboardData(text: text));
    showToast(toasts, 'Copied');
  }

  return [
    MenuEntry(
      'Reset setting',
      icon: Icons.restart_alt,
      running: 'Resetting…',
      onPick: settingChanged(file, id) && !(file?.broken ?? true)
          ? () => link.reset(id)
          : null,
    ),
    if (link.hasText && settingWritten(file, id))
      MenuEntry(
        'Show in settings.json',
        icon: Icons.data_object,
        running: '',
        onPick: () => link.daemon.leaveSettings(
          () => link.daemon.openSettings(json: true, key: id),
        ),
      ),
    MenuEntry.divider,
    MenuEntry(
      'Copy setting ID',
      icon: Icons.copy,
      running: '',
      onPick: () => copy(id),
    ),
    MenuEntry(
      'Copy setting as JSON',
      icon: Icons.data_object_outlined,
      running: '',
      onPick: () => copy('${jsonEncode(id)}: ${_inForce(file, id)}'),
    ),
  ];
}

/// The setting [id]'s marks around what [builder] draws, given the
/// Changed pill (null while at its default) and the ⋯ (its room kept, so
/// nothing moves, shown under the pointer, with the keyboard's focus in
/// the row, or while its menu is open); a right-click anywhere on it
/// opens the same menu. Only on the Mac, with a daemon that has the
/// settings file and knows the setting: else [builder] gets neither.
class SettingMarks extends StatefulWidget {
  const new({
    required this.id,
    required this.builder,
    super.key,
    this.small = false,
  });

  final String id;

  /// On a group's title: the Changed pill a size down, the title's.
  final bool small;
  final Widget Function(BuildContext context, Widget? changed, Widget? more)
  builder;

  /// The ⋯'s width, kept whether it shows or not.
  static const moreWidth = 26.0;

  @override
  State<SettingMarks> createState() => _SettingMarksState();
}

class _SettingMarksState extends State<SettingMarks> {
  bool _hover = false;
  bool _focus = false;
  bool _open = false;

  @override
  Widget build(BuildContext context) {
    final link = SettingsFileLink.mac;
    if (link == null) return widget.builder(context, null, null);
    return ValueListenableBuilder<SettingsFile?>(
      valueListenable: link,
      builder: (context, file, _) {
        if (file == null || !link.live || !link.knows(widget.id)) {
          return widget.builder(context, null, null);
        }
        final changed = settingChanged(file, widget.id)
            ? NotePill(
                'Changed',
                key: ValueKey('setting-changed ${widget.id}'),
                tone: NoteTone.accent,
                tip: 'Set in settings.json',
                small: widget.small,
              )
            : null;
        final shown = _hover || _focus || _open;
        final more = SizedBox(
          width: SettingMarks.moreWidth,
          child: Opacity(
            opacity: shown ? 1 : 0,
            child: MenuIcon.line(
              LineIcon.more,
              key: ValueKey('setting-more ${widget.id}'),
              tooltip: 'Setting actions',
              heldOpen: true,
              filter: false,
              entries: settingMenu(context, link, widget.id),
              onOpen: () => setState(() => _open = true),
              onClose: () => setState(() => _open = false),
            ),
          ),
        );
        return Menu(
          filter: false,
          entries: settingMenu(context, link, widget.id),
          builder: (context, open) => Focus(
            canRequestFocus: false,
            skipTraversal: true,
            onFocusChange: (f) => setState(() => _focus = f),
            child: MouseRegion(
              onEnter: (_) => setState(() => _hover = true),
              onExit: (_) => setState(() => _hover = false),
              // design: a row's right-click opens its menu, as VS Code's
              child: GestureDetector(
                behavior: HitTestBehavior.translucent,
                onSecondaryTapUp: (d) => open(d.localPosition),
                child: widget.builder(context, changed, more),
              ),
            ),
          ),
        );
      },
    );
  }
}

import 'package:nushi/controls/menu.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/native/native.dart';
import 'package:nushi/settings/settings.dart';
import 'package:nushi/settings/settings_broken_notice.dart';
import 'package:nushi/settings/settings_fonts.dart';
import 'package:nushi/settings/settings_rows.dart';
import 'package:nushi/settings/terminal_preview.dart';
import 'package:nushi/theme/theme.dart';

const _sizes = [10.0, 11.0, 12.0, 12.5, 13.0, 14.0, 15.0, 16.0, 18.0, 20.0];

/// Settings › Terminal: the font, its size, and a preview.
class TerminalSection extends StatefulWidget {
  const new({this.daemon, super.key});

  /// Whose settings file Open in… opens; none, none.
  final Daemon? daemon;

  @override
  State<TerminalSection> createState() => _TerminalSectionState();
}

class _TerminalSectionState extends State<TerminalSection> {
  final Future<List<String>> _families = installedFamilies(
    native.fonts.monospaced,
    bundled: NushiTheme.codeFont,
  );

  @override
  Widget build(BuildContext context) => SettingsPage(
    title: 'Terminal',
    children: [
      if (widget.daemon case final d?) SettingsBrokenNotice(d),
      SettingsGroup(
        children: [
          SettingsRow(
            'Font family',
            setting: 'terminal.font',
            description: 'Nushi adds Nerd Font icons automatically.',
            control: FontField(
              picked: terminalFont,
              bundled: NushiTheme.codeFont,
              families: _families,
            ),
          ),
          const SettingsRow(
            'Font size',
            setting: 'terminal.fontSize',
            control: TerminalSizeField(steps: true),
          ),
        ],
      ),
      const TerminalPreview(),
    ],
  );
}

/// Appearance shares the menu. Terminal also steps through the same sizes
/// so the preview stays visible while comparing them.
class TerminalSizeField extends StatelessWidget {
  const new({this.steps = false, super.key});

  final bool steps;

  static String _label(double size) =>
      '$size'.replaceFirst(RegExp(r'\.0$'), '');

  @override
  Widget build(BuildContext context) => ValueListenableBuilder(
    valueListenable: terminalFontSize,
    builder: (context, size, _) {
      final label = Text(_label(size), textAlign: TextAlign.center);
      final menu = MenuField(
        entries: [
          for (final s in _sizes)
            MenuEntry(
              _label(s),
              checked: size == s,
              onPick: () => terminalFontSize.value = s,
            ),
        ],
        label: steps
            ? ConstrainedBox(
                constraints: const BoxConstraints(minWidth: 30),
                child: label,
              )
            : label,
        compact: steps,
      );
      if (!steps) return menu;
      final t = NushiTheme.of(context).t;
      final scale = ControlSize.of(context);
      // A size from JSON can fall between two menu entries.
      Widget step(IconData icon, String tooltip, double? next) => IconTap(
        icon,
        tooltip: tooltip,
        padding: (scale.height - 16) / 2,
        onTap: next == null ? null : () => terminalFontSize.value = next,
      );
      final divider = Container(color: t.segment, width: 1, height: 16);
      return DecoratedBox(
        decoration: BoxDecoration(
          color: t.lifted,
          borderRadius: BorderRadius.circular(scale.radius),
        ),
        child: Row(
          mainAxisSize: MainAxisSize.min,
          children: [
            step(
              Icons.remove,
              'Decrease font size',
              _sizes.where((s) => s < size).lastOrNull,
            ),
            divider,
            menu,
            divider,
            step(
              Icons.add,
              'Increase font size',
              _sizes.where((s) => s > size).firstOrNull,
            ),
          ],
        ),
      );
    },
  );
}

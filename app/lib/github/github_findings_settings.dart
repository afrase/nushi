import 'package:flutter/services.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/settings/file_settings.dart';
import 'package:nushi/settings/settings.dart';
import 'package:nushi/settings/settings_rows.dart';
import 'package:nushi/theme/theme.dart';

/// The most characters (code points) one comma-separated word of the
/// review bots' fields may have: the settings file's limit for each item
/// of `github.reviewBots.logins` and `github.reviewBots.headings`.
const findingWordMax = 100;

/// What the review bots' fields take: no control character (a tab
/// pasted), and no word longer than [findingWordMax], which the settings
/// file would refuse; such an edit is refused whole.
final findingWordsLimits = <TextInputFormatter>[
  FilteringTextInputFormatter.deny(RegExp('[\u0000-\u001F\u007F-\u009F]')),
  TextInputFormatter.withFunction(
    (old, next) =>
        commaList(next.text).any((w) => w.runes.length > findingWordMax)
        ? old
        : next,
  ),
];

/// Settings › GitHub's Review bots: off at first; on, a pull request's
/// merge status card (its Comments) lists the must-address findings read
/// out of the
/// named bots' reviews (the list items under a heading with one of the
/// words given), a guess at one bot's Markdown that only fits some.
class FindingsGroup extends StatefulWidget {
  const new({super.key});

  @override
  State<FindingsGroup> createState() => _FindingsGroupState();
}

class _FindingsGroupState extends State<FindingsGroup> {
  late final _bots = TextEditingController(text: githubFindingBots.value);
  late final _headings = TextEditingController(
    text: githubFindingHeadings.value,
  );

  @override
  void dispose() {
    _bots.dispose();
    _headings.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    // Leave as much room for the hint as the field takes, plus the
    // setting's menu and gaps. Otherwise use a line of its own.
    const fieldWidth = 260.0;
    const stackBelow = 2 * fieldWidth + 40;
    Widget field(
      TextEditingController c,
      ValueNotifier<String> to,
      String hint,
    ) => SizedBox(
      width: fieldWidth,
      child: TextField(
        controller: c,
        inputFormatters: findingWordsLimits,
        style: theme.code(t.text, size: 12),
        decoration: InputDecoration(hintText: hint, isDense: true),
        onChanged: (v) => to.value = v,
      ),
    );
    return ValueListenableBuilder(
      valueListenable: githubFindings,
      builder: (context, on, _) => SettingsGroup(
        title: 'Review bots',
        footer: on
            ? const Text(
                "The list items under such a heading in a bot's newest "
                'review; Comments keeps its message.',
              )
            : null,
        children: [
          SettingsRow(
            "Show bots' findings to address",
            setting: 'github.reviewBots.showFindings',
            description: 'What a review bot says must be fixed.',
            control: SettingsSwitch(
              value: on,
              onChanged: (v) => githubFindings.value = v,
            ),
          ),
          if (on) ...[
            SettingsRow(
              'Bot logins',
              setting: 'github.reviewBots.logins',
              description: 'Comma-separated',
              stackBelow: stackBelow,
              control: field(_bots, githubFindingBots, 'github-actions'),
            ),
            SettingsRow(
              'Heading that starts the findings',
              setting: 'github.reviewBots.headings',
              description: 'Any of these words, comma-separated, any case',
              stackBelow: stackBelow,
              control: field(
                _headings,
                githubFindingHeadings,
                findingHeadingsDefault,
              ),
            ),
          ],
        ],
      ),
    );
  }
}

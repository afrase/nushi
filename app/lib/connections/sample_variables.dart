import 'dart:async';

import 'package:nushi/connections/template_preview.dart';
import 'package:nushi/controls/menu.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart' show DeshiTemplateField;
import 'package:nushi/motion/motion.dart';
import 'package:nushi/theme/theme.dart';

/// The selected variables override either preset until removed or the example
/// closes. They never change a template or the samples used by the editors.
class SampleVariables extends StatefulWidget {
  const new(this.sample, this.fields, {required this.onChanged, super.key});

  final TemplateSample sample;
  final List<DeshiTemplateField> fields;
  final ValueChanged<Map<String, String>> onChanged;

  @override
  State<SampleVariables> createState() => _SampleVariablesState();
}

class _SampleVariablesState extends State<SampleVariables> {
  final _values = <String, String>{};
  Timer? _typing;

  @override
  void dispose() {
    _typing?.cancel();
    super.dispose();
  }

  // Freeze the values across the two render requests. Flush any pending
  // text edit when a switch or a removal changes the example immediately.
  void _send() => widget.onChanged(Map.unmodifiable(_values));

  void _change(String name, String? value, {bool typing = false}) {
    _typing?.cancel();
    if (value == null) {
      _values.remove(name);
    } else {
      _values[name] = value;
    }
    if (typing) {
      _typing = Timer(Waits.typing, _send);
    } else {
      _send();
    }
  }

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final entries = <MenuEntry>[];
    for (final field in widget.fields) {
      if (_values.containsKey(field.name)) continue;
      final value = widget.sample.plain ? field.plain : field.git;
      entries.add(
        MenuEntry(
          '.${field.name}',
          detail: value,
          tooltip: field.description,
          onPick: () => _change(field.name, value),
        ),
      );
    }
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      spacing: 10,
      children: [
        TemplateSampleBar(
          widget.sample,
          extra: MenuButton(
            label: 'Add variable',
            icon: Icons.add,
            entries: entries,
          ),
        ),
        if (_values.isNotEmpty)
          Container(
            decoration: BoxDecoration(
              color: t.base,
              borderRadius: BorderRadius.circular(NushiTheme.card),
            ),
            padding: const EdgeInsets.all(12),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              spacing: 8,
              children: [
                for (final entry in _values.entries)
                  _row(theme, entry.key, entry.value),
              ],
            ),
          ),
      ],
    );
  }

  Widget _row(NushiTheme theme, String name, String value) {
    final t = theme.t;
    final toggle = name == 'InGit' || name == 'PruneContext';
    return Row(
      key: ValueKey('sample $name'),
      spacing: 8,
      children: [
        SizedBox(
          width: 128,
          child: Text('.$name', style: theme.code(t.textSecondary, size: 12)),
        ),
        if (toggle) ...[
          Semantics(
            label: name,
            child: Toggle(
              value: value == 'true',
              onChanged: (on) => _change(name, '$on'),
            ),
          ),
          Expanded(child: Text(value, style: theme.code(t.text, size: 12))),
        ] else
          Expanded(
            child: Semantics(
              label: name,
              child: TextFormField(
                initialValue: value,
                autocorrect: false,
                enableSuggestions: false,
                keyboardType: name == 'ContextWindow'
                    ? TextInputType.number
                    : TextInputType.text,
                style: theme.code(t.text, size: 12),
                decoration: const InputDecoration(isDense: true),
                onChanged: (text) => _change(name, text, typing: true),
              ),
            ),
          ),
        IconTap(
          Icons.close,
          size: 14,
          tooltip: 'Restore $name to the sample value',
          onTap: () => _change(name, null),
        ),
      ],
    );
  }
}

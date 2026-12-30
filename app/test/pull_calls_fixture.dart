import 'dart:convert';
import 'dart:io';

import 'package:nushi/gen/nushi/v1/nushi.pb.dart';

/// One of internal/features/chats/testdata/pull_calls.json's calls, which
/// the daemon's pushed_test.go reads too: `item` is the tool call, `opens`
/// says it links the pull request its output names as one it opened,
/// `pushes` that it may have pushed the chat's branch.
typedef PullCall = ({Item item, bool opens, bool pushes});

/// The daemon's calls that push or open a pull request, and the ones that
/// don't (the tests run in app/).
List<PullCall> pullCalls() {
  final file = jsonDecode(
    File('../internal/features/chats/testdata/pull_calls.json')
        .readAsStringSync(),
  ) as Map<String, Object?>;
  return [
    for (final c in (file['calls']! as List).cast<Map<String, Object?>>())
      (
        item: Item(
          id: 't',
          kind: ItemKind.ITEM_KIND_TOOL_CALL,
          status: c['status'] as String? ?? 'completed',
          title: c['title'] as String? ?? '',
          input: c['input'] as String? ?? '',
          tool: c['tool'] as String? ?? '',
          toolKind: c['toolKind'] as String? ?? '',
          mcpTool: c['mcpTool'] as String? ?? '',
          text: 'https://github.com/a/b/pull/7',
        ),
        opens: c['opens']! as bool,
        pushes: c['pushes']! as bool,
      ),
  ];
}

/// What [c] is, for a failure's reason.
String pullCallName(PullCall c) =>
    '${c.item.title} ${c.item.input} ${c.item.tool} ${c.item.status}';

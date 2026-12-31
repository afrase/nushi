import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/github/pulls/pull_link.dart';

void main() {
  test('only a completed push or create from the daemon asks again', () {
    final it = Item(
      kind: ItemKind.ITEM_KIND_TOOL_CALL,
      status: 'completed',
      title: 'git push',
    );
    expect(pushedOrOpened(it), isFalse);
    it.pullActions = PullCallActions(merge: true);
    expect(pushedOrOpened(it), isFalse);
    it.pullActions = PullCallActions(creates: 1);
    expect(pushedOrOpened(it), isTrue);
    it.pullActions = PullCallActions(push: true);
    expect(pushedOrOpened(it), isTrue);
    it.status = 'failed';
    expect(pushedOrOpened(it), isFalse);
    it
      ..status = 'completed'
      ..kind = ItemKind.ITEM_KIND_AGENT_MESSAGE;
    expect(pushedOrOpened(it), isFalse);
  });
}

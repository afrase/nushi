import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/github/pulls/pull_link.dart';

import 'pull_calls_fixture.dart';

void main() {
  test("a push or a new pull request asks for the chat's again, by the "
      "daemon's calls", () {
    final calls = pullCalls();
    expect(calls, isNotEmpty);
    for (final c in calls) {
      expect(pushedOrOpened(c.item), c.pushes, reason: pullCallName(c));
    }
    expect(
      pushedOrOpened(
        Item(
          kind: ItemKind.ITEM_KIND_AGENT_MESSAGE,
          text: 'git push',
          status: 'completed',
        ),
      ),
      isFalse,
    );
  });
}

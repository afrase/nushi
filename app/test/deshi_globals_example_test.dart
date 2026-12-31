import 'dart:async';

import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';

import 'connections_fixture.dart';
import 'fake_daemon.dart';
import 'harness.dart';
import 'settings_harness.dart';

final Finder _toggle = find.byKey(const ValueKey('preview-globals'));

Future<(FakeDaemon, Daemon)> _example(WidgetTester tester, {int? api}) async {
  final fake = settingsFake();
  fake.answer = FakeConnections(bakeryAndGarden()).over(fake.answer);
  if (api != null) {
    fake.on((r) => r is PingRequest ? PingResponse(apiVersion: api) : null);
  }
  final d = await fake.connect(tester);
  await pumpSettings(tester, d, SettingsSection.connections);
  await tapInSight(tester, buttonLabeled('Show example'));
  return (fake, d);
}

String _message(WidgetTester tester) => tester
    .widget<SelectableText>(find.byType(SelectableText).last)
    .textSpan!
    .toPlainText();

void main() {
  setUpAll(loadFonts);

  testWidgets('the example reads globals once per opt-in, never on open', (
    tester,
  ) async {
    final (fake, d) = await _example(tester);
    final reads = fake.calls.whereType<PreviewDeshiGlobalsRequest>();
    expect(reads, isEmpty);
    expect(_message(tester), contains('- proof:'));
    await tapInSight(tester, _toggle);
    expect(_message(tester), contains('<mcp_servers>\n- garden\n- nushi\n'));
    expect(_message(tester), contains('- bloom: Check flowering times.'));
    expect(_message(tester), isNot(contains('gopls')));
    expect(_message(tester), isNot(contains('proof:')));
    await tapInSight(tester, buttonLabeled('macOS, Git repository'));
    await tapInSight(tester, find.text('Linux, plain folder'));
    expect(_message(tester), contains('cwd: /work/notes'));
    expect(_message(tester), contains('/home/demo/.agents/skills'));
    await tapInSight(tester, buttonLabeled('Done'));
    await tapInSight(tester, buttonLabeled('Show example'));
    expect(_message(tester), contains('- proof:'));
    expect(reads, hasLength(1));
    const problem = "Couldn't read global skills.";
    fake.on(
      (r) => r is PreviewDeshiGlobalsRequest
          ? PreviewDeshiGlobalsResponse(servers: ['nushi'], problem: problem)
          : null,
    );
    await tapInSight(tester, _toggle);
    expect(reads, hasLength(2));
    expect(find.text(problem), findsOne);
    expect(_message(tester), isNot(contains('<skills>')));
    expect(
      _message(tester),
      contains('<mcp_servers>\n- nushi\n</mcp_servers>'),
    );
    expect(fake.settingsEdits, isEmpty);
    await tapInSight(tester, buttonLabeled('Done'));
    await closeView(tester, d);
  }, variant: macAndLinux);

  testWidgets('switching back to samples discards a late response', (
    tester,
  ) async {
    final (fake, d) = await _example(tester);
    final slow = Completer<PreviewDeshiGlobalsResponse>();
    fake.on((r) => r is PreviewDeshiGlobalsRequest ? slow.future : null);
    await tapInSight(tester, _toggle);
    await tapInSight(tester, _toggle);
    slow.complete(PreviewDeshiGlobalsResponse(servers: ['garden']));
    await tester.pumpAndSettle();
    expect(_message(tester), contains('- gopls'));
    expect(_message(tester), isNot(contains('garden')));
    await tapInSight(tester, buttonLabeled('Done'));
    await closeView(tester, d);
  }, variant: macAndLinux);

  testWidgets('older daemons still show the sample without new controls', (
    tester,
  ) async {
    final (fake, d) = await _example(tester, api: deshiSampleValuesApi - 1);
    expect(_toggle, findsNothing);
    expect(buttonLabeled('Add variable'), findsNothing);
    expect(_message(tester), contains('- proof:'));
    expect(fake.calls.whereType<PreviewDeshiGlobalsRequest>(), isEmpty);
    await tapInSight(tester, buttonLabeled('Done'));
    await closeView(tester, d);
  }, variant: onMac);
}

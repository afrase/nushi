// Settings' JSON view and the file on disk (ADR 0166): what the editor
// holds is what its next save is checked against, whatever the daemon
// or another editor did to the file meanwhile.
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';

import 'fake_daemon.dart';
import 'harness.dart';
import 'settings_json_harness.dart';

void main() {
  setUpAll(loadFonts);

  testWidgets('a save the daemon adds to (its one-time move) is read '
      'again, so the next save keeps what was added', (tester) async {
    final fake = fakeWithSize();
    fake.on((input) {
      if (input is! SaveSettingsTextRequest || fake.settingsSaves.length > 1) {
        return null;
      }
      // The daemon's move adds the old settings to the first good save,
      // the watch telling first, as it usually does.
      fake
        ..settingsText =
            '{\n  "terminal.fontSize": 14,\n  "logs.debugLines": true\n}\n'
        ..settingsValues['logs.debugLines'] = 'true'
        ..settingsChanged();
      return SaveSettingsTextResponse(file: fake.settingsFile());
    });
    final d = await jsonApp(tester, fake);
    await openJson(tester);
    await typeInJson(tester, d, 2, ' ', column: 22);
    await press(tester, LogicalKeyboardKey.keyS, cmd: true);
    await tester.pumpAndSettle();
    expect(jsonText(d), contains('"logs.debugLines": true'));
    expect(jsonUnsaved, findsNothing);

    await typeInJson(tester, d, 1, '"vim.enable": true, ');
    await press(tester, LogicalKeyboardKey.keyS, cmd: true);
    await tester.pumpAndSettle();
    expect(fake.settingsSaves, hasLength(2));
    expect(fake.settingsText, contains('"logs.debugLines": true'));
    expect(jsonChanged, findsNothing, reason: 'saved on the text it held');
    await closeView(tester, d);
  }, variant: onMac);
}

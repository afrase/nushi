import 'dart:async';

import 'package:connectrpc/connect.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';

import '../fake_daemon.dart';

// The agent switch's states for Settings › Assistant (U1), on FakeDaemon:
// a switch the daemon refuses, one that waits, and the schedules with no
// run or with the dream's.

extension U1Fakes on FakeDaemon {
  /// SetAssistantAgent refused as the daemon refuses it, with [why].
  void refuseSwitch(String why) => on(
    (input) => input is SetAssistantAgentRequest
        ? Future<Object?>.error(ConnectException(Code.failedPrecondition, why))
        : null,
  );

  /// SetAssistantAgent waits until the answer completes, then switches
  /// as the fake does.
  Completer<void> holdSwitch() {
    final held = Completer<void>();
    on(
      (input) => input is SetAssistantAgentRequest
          ? held.future.then((_) => null)
          : null,
    );
    return held;
  }

  /// No schedule's run is going: the fixture's ended.
  void noRuns() {
    for (final s in schedules) {
      s.clearRunning();
    }
  }

  /// Only the dream runs now.
  void dreamGoing() {
    noRuns();
    for (final s in schedules.where((s) => s.dream)) {
      s.running = ScheduleRun(id: 'dream-now', file: s.file, name: s.name);
    }
  }
}

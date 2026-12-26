import 'dart:async';

import 'package:flutter/foundation.dart' show ValueNotifier;
import 'package:nushi/agents/agents.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/native/conventions.dart' show phoneHost;
import 'package:nushi/run_state.dart';

/// The agent the user last trusted a folder for, and how often they have
/// trusted one: what the app knows of that agent's servers there is old
/// from then on.
final ValueNotifier<(String agent, int times)> trustGiven = runValue(('', 0));

/// What a trust card holds back until its folder's code is approved; each
/// case says what didn't happen when the card is left unanswered.
enum TrustFor {
  /// A new chat starting in the folder.
  start,

  /// An agent's session opening as a chat in the folder.
  open,

  /// A chat moving into the folder.
  move;

  /// "Didn't start Claude in site", for [agent] (Agent.name) and the
  /// folder's shown name [where].
  String didnt(String agent, String where) => switch (this) {
    start => "Didn't start ${agentTitle(agent)} in $where",
    open => "Didn't open the session in $where",
    move => "Didn't move the chat to $where",
  };
}

/// What [folder] would have the agent run, shown before a chat starts or
/// moves there; [answer] is true for "Start anyway". An agent built into
/// Nushi (`Agent.builtIn`, Deshi) runs none of it by itself: Nushi keeps
/// the project's MCP servers from it until they are allowed ([holdsBack]),
/// so the card says that, and a chat can start [without] them.
class TrustAsk {
  new(this.folder, this.action, this.runs, this.agent, {this.shownAs});

  final String folder;

  /// What the card calls the folder, when not its name: "Pull request
  /// #12" for a pull request's head, checked out in a worktree since gone.
  final String? shownAs;
  final TrustFor action;
  final List<FolderRun> runs;
  final String agent; // the agent that runs them (Agent.name)
  final answer = Completer<bool>();

  /// Whether the user chose to start without what the card shows, which
  /// then stays untrusted.
  bool without = false;

  void decide({required bool start, bool without = false}) {
    if (answer.isCompleted) return;
    this.without = without;
    answer.complete(start);
  }

  /// Whether the agent leaves out what nobody allowed.
  bool get holdsBack => knownAgents[agent]?.builtIn ?? false;

  /// Whether a chat can start without what the card shows. Not at a pull
  /// request's head: the daemon starts there without asking, unless the
  /// same was allowed before.
  bool get canLeaveOut => holdsBack && shownAs == null;

  /// What the button that goes on with all of it says.
  String get goOn => holdsBack ? '$_verb with them' : 'Start anyway';

  /// What the button that goes on without it says ([canLeaveOut]).
  String get goOnWithout => '$_verb without them';

  String get _verb => action == TrustFor.move ? 'Move' : 'Start';

  /// What didn't happen, said when the user leaves the card unanswered:
  /// "Didn't start Claude in site: its code wasn't approved."
  String get left =>
      '${action.didnt(agent, _where)}: its '
      "${holdsBack ? "MCP servers weren't" : "code wasn't"} approved.";

  String get _where => shownAs ?? folder.substring(folder.lastIndexOf('/') + 1);
}

/// The screen a start is for, when it asks on its own rather than in the
/// window's trust card (`Daemon.trustAsk`): the phone's New chat, which can
/// be gone, or another one there, by the time the daemon has read the folder.
class StartFor {
  const new({required this.ask, required this.wanted});

  /// Shows a trust question there, and gives its answer.
  final Future<bool> Function(TrustAsk ask) ask;

  /// Whether it's still there. Once it isn't nothing is asked, trusted or
  /// started for it.
  final bool Function() wanted;
}

/// A move the phone has no card to ask about: the folder runs code of its
/// own, and the phone asks that only on its new-chat screen. It ends the
/// move saying where to approve it, rather than leave it waiting on a
/// card no screen shows.
class TrustOnComputer implements Exception {
  new(this.ask);

  final TrustAsk ask;

  @override
  String toString() =>
      '${ask.action.didnt(ask.agent, ask._where)}: its folder runs code of '
      'its own. Move it from your ${phoneHost.machine}, where you can '
      'approve that.';
}

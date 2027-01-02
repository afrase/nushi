import 'dart:async';

import 'package:flutter/foundation.dart';
import 'package:nushi/agents/agents.dart';
import 'package:nushi/composer/local_drafts.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';

/// Why a provider check failed to return a usable model list.
///
/// [DraftChoices] keeps the previous list. For errors reading local options,
/// see [DraftChoices.loadError].
final class DraftRefreshProblem {
  const new({this.said, this.error});

  /// The daemon's reply, or null if the call failed.
  ///
  /// A reply can report a problem even when the model count includes saved
  /// models. A count of zero also means the check found no usable list.
  final TestConnectionResponse? said;

  /// The error if the call failed before the daemon replied. A lost connection
  /// to the daemon says nothing about the provider.
  final Object? error;
}

/// Model and effort options for a desktop draft.
///
/// Call [load] for the initial list. Changing the model repeats the local
/// read. The controller clears the previous options when the agent or
/// folder changes or the daemon reconnects. If no models are available,
/// the controller retries the read when the agent list changes.
///
/// Only [refresh] can contact a provider.
final class DraftChoices extends ChangeNotifier {
  new(this._daemon, this.draft) {
    draft.agent.addListener(_moved);
    draft.folder.addListener(_moved);
    draft.model.addListener(_picked);
    draft.effort.addListener(notifyListeners);
    agentList.addListener(_listed);
    _stopWaiting = _daemon.whenBack(_back);
  }

  /// How long the client waits for a local read before reporting [loadError].
  @visibleForTesting
  static const readWait = Duration(seconds: 5);

  /// How long the client waits for a provider check. This allows time for the
  /// daemon to read the shell environment and contact the provider. A timeout
  /// stops the wait, not the underlying call.
  @visibleForTesting
  static const checkWait = Duration(seconds: 45);

  final Daemon _daemon;

  /// The draft owns the requested model and effort. The controller never
  /// replaces either choice, even if the provider stops listing it.
  final LocalDraft draft;
  late VoidCallback _stopWaiting;
  bool _disposed = false;

  var _known = _Known();

  // The read whose reply counts: the newest, or null if none is on its way.
  Object? _reading;

  // The provider checks on their way, which a daemon's drafts share.
  static final _checks = Expando<Map<String, Future<TestConnectionResponse>>>(
    'draft checks',
  );

  /// Whether the local daemon supports draft options. This stays false until
  /// the app knows the daemon's API version.
  bool get supported => !_daemon.remote && _daemon.daemonApi >= draftOptionsApi;

  /// Options for this agent and folder, or null before the first reply.
  ///
  /// A complete, nonempty list or a reply that requires setup replaces all
  /// previous options. For other replies that name providers, the controller
  /// uses each provider's new models if present. It keeps earlier models
  /// only for listed providers with no new list. It drops omitted providers.
  ///
  /// Without provider names, a nonempty partial list can replace another
  /// partial list but not a complete one. See [stale] for retained data.
  /// Use [model] and [effort] for the current choices.
  GetDraftOptionsResponse? get options => _known.options;

  /// Whether the controller is reading local options.
  bool get loading => _reading != null;

  /// The error from the last local read, if any. Call [load] to retry.
  Object? get loadError => _known.error;

  /// Whether the last local read kept any earlier options. This can apply to
  /// just one provider or to the entire list. A partial reply alone does not
  /// make the list stale. See [problem] for provider check failures.
  bool get stale => _known.stale;

  /// The requested model, even if absent from [options]. Otherwise returns
  /// the daemon's suggestion or an empty string. The controller never saves
  /// a suggestion in [draft] or substitutes one for a missing choice.
  String get model => draft.model.value.isNotEmpty
      ? draft.model.value
      : _suggested(options?.model);

  /// The requested effort, even if unavailable. Without a request, returns
  /// the daemon's suggestion for [model] or an empty string.
  String get effort {
    if (draft.effort.value.isNotEmpty) return draft.effort.value;
    final said = options;
    return said != null && said.model.value == model
        ? _suggested(said.effort)
        : '';
  }

  /// The entry with the exact [model] value, or null if none matches.
  DraftModel? get selected =>
      options?.models.where((m) => m.value == model).firstOrNull;

  // One that was requested was the draft's pick, which it has no more. One in
  // place of a missing pick is a fallback, which is the user's to choose.
  static String _suggested(DraftPick? pick) =>
      pick == null ||
          pick.missing.isNotEmpty ||
          pick.source == DraftPickSource.DRAFT_PICK_SOURCE_REQUESTED
      ? ''
      : pick.value;

  /// Whether a refresh for [provider] is in progress for this draft.
  bool refreshing(String provider) => _known.refreshes.containsKey(provider);

  /// The last check failure for [provider], if any. Retrying the check or
  /// changing the model clears it.
  DraftRefreshProblem? problem(String provider) => _known.problems[provider];

  /// Reads options without contacting a provider. Only the latest read can
  /// update [options] or [loadError].
  Future<void> load() async {
    if (_disposed) return;
    final agent = draft.agent.value;
    final reading = _reading = agent.isEmpty ? null : Object();
    notifyListeners();
    if (reading == null) return;
    GetDraftOptionsResponse? said;
    Object? error;
    try {
      said = await _daemon
          .draftOptions(agent, draft.folder.value, model: draft.model.value)
          .timeout(readWait);
    } on Object catch (e) {
      error = e;
    }
    if (_reading != reading) return;
    _reading = null;
    _known.take(said, error);
    notifyListeners();
  }

  /// Checks one Deshi provider on explicit request. Does nothing unless
  /// [supported] is true and [options] lists [provider] by name.
  ///
  /// Drafts on the same daemon share concurrent checks for the same provider.
  /// A successful check triggers a local read for the current model. A failure
  /// updates [problem] only if the requested model still matches. A local
  /// read failure or timeout sets [loadError].
  ///
  /// The controller ignores the result if the agent or folder changed or the
  /// daemon reconnected during the check.
  Future<void> refresh(String provider) {
    final known = _known;
    if (known.refreshes[provider] case final running?) return running;
    final listed = known.options?.providers.contains(provider) ?? false;
    if (!supported || !listed) return Future.value();
    known.problems.remove(provider);
    final run = known.refreshes[provider] = _refresh(known, provider);
    notifyListeners();
    return run;
  }

  Future<void> _refresh(_Known known, String provider) async {
    final picked = draft.model.value;
    DraftRefreshProblem? problem;
    try {
      final said = await _check(provider);
      final good = said.problem.isEmpty && said.failure.isEmpty && !said.noList;
      // A failed check can still count previously saved models.
      if (!good || said.models == 0) problem = DraftRefreshProblem(said: said);
    } on Object catch (e) {
      problem = DraftRefreshProblem(error: e);
    }
    if (!identical(_known, known)) return;
    if (problem == null) {
      await load(); // for the model picked by now
      if (!identical(_known, known)) return;
    } else if (draft.model.value == picked) {
      known.problems[provider] = problem;
    }
    unawaited(known.refreshes.remove(provider)); // this one
    notifyListeners();
  }

  Future<TestConnectionResponse> _check(String provider) {
    final checks = _checks[_daemon] ??= _checksUntilBack(_daemon);
    return checks[provider] ??= _daemon.client
        .testConnection(TestConnectionRequest(name: provider))
        .timeout(checkWait)
        // Not its result: whenComplete would wait for it, and it is this one.
        .whenComplete(() => unawaited(checks.remove(provider)));
  }

  // Once the daemon is back its drafts share new checks, also if none was open
  // then. An old check's end takes it from the old ones alone.
  static Map<String, Future<TestConnectionResponse>> _checksUntilBack(
    Daemon daemon,
  ) {
    daemon.whenBack(() => _checks[daemon] = null);
    return {};
  }

  void _moved() {
    _known = _Known();
    unawaited(load());
  }

  void _picked() {
    if (draft.switching) return;
    _known.problems.clear();
    unawaited(load());
  }

  // A daemon that just started says nothing of Deshi's models until it has
  // looked for the agents, which the first read is too early for.
  void _listed() {
    if (options?.models.isEmpty ?? true) unawaited(load());
  }

  void _back() {
    _stopWaiting = _daemon.whenBack(_back);
    _moved(); // its connections may be others by now
  }

  @override
  void dispose() {
    _disposed = true;
    _stopWaiting();
    draft.agent.removeListener(_moved);
    draft.folder.removeListener(_moved);
    draft.model.removeListener(_picked);
    draft.effort.removeListener(notifyListeners);
    agentList.removeListener(_listed);
    _reading = null;
    _known = _Known();
    super.dispose();
  }
}

/// What is known for one agent in one folder while the daemon stays. A change
/// of any starts anew, so a late reply can't put the old one's models or
/// problems there.
class _Known {
  GetDraftOptionsResponse? options;
  bool stale = false;
  Object? error;
  final refreshes = <String, Future<void>>{};
  final problems = <String, DraftRefreshProblem>{};

  void take(GetDraftOptionsResponse? said, Object? error) {
    this.error = error;
    final had = options;
    if (said == null) {
      stale = had != null;
      return;
    }
    // A setup requirement supersedes even a complete list.
    final whole =
        said.state == DraftOptionsState.DRAFT_OPTIONS_STATE_NEEDS_SETUP ||
        said.models.isNotEmpty && !said.partial;
    if (had == null || had.models.isEmpty || whole) {
      options = said;
      stale = false;
    } else if (said.providers.isNotEmpty) {
      // Keep older models only for providers still listed without models.
      final read = {for (final m in said.models) m.provider};
      final models = [
        for (final p in said.providers)
          for (final m in (read.contains(p) ? said : had).models)
            if (m.provider == p) m,
      ];
      stale = models.length > said.models.length;
      options = said
        ..models.clear()
        ..models.addAll(models);
    } else {
      // Without provider names, we cannot merge lists by provider.
      stale = said.models.isEmpty || !had.partial;
      if (!stale) options = said;
    }
  }
}

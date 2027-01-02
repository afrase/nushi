import 'dart:async';

import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/composer/draft_choices.dart';
import 'package:nushi/composer/local_drafts.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/text/plain_text.dart' show capital;

import 'fake_daemon.dart';
import 'harness.dart';

/// The daemon's saved models by provider, and its picks for a draft as
/// internal/features/chats/draft.go makes them. A test completes each check.
class DraftBakery {
  new() {
    fake.on((r) {
      if (r is GetDraftOptionsRequest) {
        read.add(r);
        return reads?.call(r) ?? options(r);
      }
      if (r is! TestConnectionRequest) return null;
      checked.add(r.name);
      checks.add(Completer());
      return checks.last.future;
    });
  }

  final fake = FakeDaemon([]);
  final saved = <String, List<String>>{
    'oven': ['rye'],
    'mill': [],
  };
  String remembered = 'oven/rye';

  /// Each model's effort levels by its value, its default first. With none
  /// for any model, every pick is on 'low'.
  final efforts = <String, List<String>>{};
  final checks = <Completer<TestConnectionResponse>>[];

  /// Answers a read in place of [options], unless it gives null.
  Object? Function(GetDraftOptionsRequest)? reads;

  /// Every read and each provider checked, as they came: [FakeDaemon.calls]
  /// has a call only once it is answered.
  final read = <GetDraftOptionsRequest>[];
  final checked = <String>[];

  GetDraftOptionsResponse options(GetDraftOptionsRequest r) {
    final models = [
      for (final MapEntry(key: provider, value: ids) in saved.entries)
        for (final id in ids)
          DraftModel(
            value: '$provider/$id',
            provider: provider,
            id: id,
            name: capital(id),
            effort: _effort(efforts['$provider/$id']),
          ),
    ];
    bool has(String model) => models.any((m) => m.value == model);
    final wanted = r.model.isNotEmpty ? r.model : remembered;
    final only = r.model.isEmpty && models.length == 1;
    final pick = has(wanted)
        ? DraftPick(
            value: wanted,
            source: r.model.isEmpty
                ? DraftPickSource.DRAFT_PICK_SOURCE_REMEMBERED
                : DraftPickSource.DRAFT_PICK_SOURCE_REQUESTED,
          )
        : DraftPick(
            value: only ? models.single.value : '',
            source: only
                ? DraftPickSource.DRAFT_PICK_SOURCE_DEFAULT
                : DraftPickSource.DRAFT_PICK_SOURCE_NONE,
            missing: wanted,
          );
    final levels = efforts.isEmpty ? null : efforts[pick.value] ?? [];
    return GetDraftOptionsResponse(
      state: models.isEmpty
          ? DraftOptionsState.DRAFT_OPTIONS_STATE_NEEDS_SETUP
          : DraftOptionsState.DRAFT_OPTIONS_STATE_KNOWN,
      providers: saved.keys,
      models: models,
      model: pick,
      effort: pick.value.isEmpty || levels != null && levels.isEmpty
          ? DraftPick(source: DraftPickSource.DRAFT_PICK_SOURCE_NONE)
          : DraftPick(
              value: levels?.first ?? 'low',
              source: DraftPickSource.DRAFT_PICK_SOURCE_DEFAULT,
            ),
    );
  }

  static ConfigOption? _effort(List<String>? levels) => levels == null
      ? null
      : ConfigOption(
          id: 'effort',
          name: 'Effort',
          category: 'thought_level',
          current: levels.first,
          values: [
            for (final l in levels) ConfigValue(value: l, name: capital(l)),
          ],
        );

  /// Has [c] refresh [provider], up to where the check waits for the test.
  Future<void> refresh(
    WidgetTester tester,
    DraftChoices c, [
    String provider = 'oven',
  ]) async {
    unawaited(c.refresh(provider));
    await tester.pump();
  }

  /// Ends the last check well: [provider] now has [models].
  Future<void> lists(
    WidgetTester tester,
    String provider,
    List<String> models,
  ) async {
    saved[provider] = models;
    checks.last.complete(TestConnectionResponse(models: models.length));
    await tester.pump();
  }
}

/// A draft with the baker in a folder, on [model] and [effort] if given.
LocalDraft bakersDraft({String model = '', String effort = ''}) =>
    LocalDrafts(tempDir('dc').path).create()
      ..agent.value = 'baker'
      ..folder.value = '/work/bread'
      ..model.value = model
      ..effort.value = effort;

/// The choices of [draft] once read, closed when the test ends.
Future<DraftChoices> openChoices(Daemon d, LocalDraft draft) async {
  final choices = DraftChoices(d, draft);
  addTearDown(choices.dispose);
  await choices.load();
  return choices;
}

/// The values of the models that [c] lists, in order.
List<String> modelsOf(DraftChoices c) => [
  for (final m in c.options?.models ?? <DraftModel>[]) m.value,
];

import 'dart:convert';
import 'dart:io';

import 'package:fixnum/fixnum.dart';
import 'package:flutter/foundation.dart';

import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/native/file_mode.dart';
import 'package:nushi/run_state.dart';
import 'package:nushi/text/clock.dart';

/// What last filled each chat's context (its /context categories) and when
/// it was asked, in `context.json` in the data folder, so the Context widget
/// has it at once after the app restarts or while a turn runs. Only the
/// categories' names, counts, kinds and parts are kept, never the agent's
/// markdown; the [_keep] most recent chats. An entry none of whose
/// categories has a part (saved by an older app, or from a daemon older
/// than parts, API 141) is neither kept nor read back: it comes back the
/// next time the context is asked.
const _keep = 300;

/// `context.json`; none on the phone ([appFiles]).
File? get _file => switch (appFiles) {
  final dir? => File('$dir/context.json'),
  null => null,
};

final Map<String, (DateTime, GetContextUsageResponse)> _known = () {
  final file = _file;
  if (file == null) return <String, (DateTime, GetContextUsageResponse)>{};
  try {
    return readContexts(file.readAsStringSync());
  } on Object {
    return <String, (DateTime, GetContextUsageResponse)>{};
  }
}();

/// The contexts saved in `context.json` as [text]. Throws when it isn't
/// JSON's object.
@visibleForTesting
Map<String, (DateTime, GetContextUsageResponse)> readContexts(String text) {
  final saved = jsonDecode(text) as Map<String, Object?>;
  return {
    for (final MapEntry(:key, :value) in saved.entries)
      if (value case {'at': final int at, 'categories': final List<Object?> cs})
        if (_categories(cs) case final categories?)
          key: (
            DateTime.fromMillisecondsSinceEpoch(at),
            GetContextUsageResponse(categories: categories),
          ),
  };
}

/// The categories saved as [cs]; null when one isn't as this app writes
/// it (one without its part, saved by an older app), or none has a part.
List<ContextCategory>? _categories(List<Object?> cs) {
  final out = [
    for (final c in cs)
      if (c case {
        'name': final String name,
        'tokens': final int n,
        'percent': final num percent,
        'kind': final String kind,
        'part': final String part,
      })
        ContextCategory(
          name: name,
          tokens: Int64(n),
          percent: percent.toDouble(),
          kind: kind,
          part: part,
        ),
  ];
  return out.length == cs.length && _parted(out) ? out : null;
}

/// Whether some of [cs] says its part: every agent's harness that reads
/// categories gives one at least the conversation's; none did before API
/// 141, whose categories would read as if the agent had no buffer.
bool _parted(List<ContextCategory> cs) => cs.any((c) => c.part.isNotEmpty);

/// What each chat's context held when asked in this run, and when (a
/// markdown-only answer too): the Details panel's, kept across panels so
/// switching chats doesn't ask again.
final Map<String, (DateTime, GetContextUsageResponse)> _asked = runMap();

/// What was last asked of [chatId]'s context: in this run, else as
/// remembered from an earlier one.
(DateTime, GetContextUsageResponse)? lastContext(String chatId) =>
    _asked[chatId] ?? _known[chatId];

/// When [chatId]'s context was asked in this run; null if it wasn't.
DateTime? contextAskedAt(String chatId) => _asked[chatId]?.$1;

/// The model option each chat had when its context was last asked in this
/// run: the auto-compact window is the model's, so a card that opens on
/// another model asks again at once.
final Map<String, String?> _askedModel = runMap();

/// [chatId]'s model option when its context was last asked in this run.
String? contextModel(String chatId) => _askedModel[chatId];

/// The order of what the card does about a chat's context (an ask going
/// out, a mark set, a send done), which a clock can't give: two of them
/// may come within its tick.
var _step = 0;

/// An ask going out now, in order: [askedContext]'s `asked`.
int askStep() => ++_step;

/// Keeps [r] as what [chatId]'s context holds now, on [model], the answer
/// to the ask of [asked] ([askStep]; now when not said): for this run, and
/// on disk as [rememberContext] keeps it. It ends an [askSoon] mark only
/// when it was asked after what the mark waits on: after the send, for a
/// mark whose send is said ([sentSoon]), else after the mark; an answer
/// from before is no answer to it. Returns the mark it ended, null for
/// none.
SoonAsk? askedContext(
  String chatId,
  GetContextUsageResponse r, {
  int? asked,
  String? model,
}) {
  final step = asked ?? askStep();
  _asked[chatId] = (clock(), r);
  _askedModel[chatId] = model;
  SoonAsk? ended;
  if (_soon[chatId] case final s?) {
    final from = s.sends ? s.sent : s.step;
    if (from != null && step > from) ended = _soon.remove(chatId);
  }
  rememberContext(chatId, r);
  return ended;
}

/// A chat whose context is asked as soon as it's idle, past the minute's
/// wait ([askSoon]): `pick` the auto-compact value sent (`/autocompact
/// 300k`'s "300k"), "" for none; `stale` when what the card shows is no
/// longer the chat's (its model changed); `sends` when the card sends
/// what changes it and says when it's sent, `sent` that moment; `at` and
/// `step` when it was set, in time and in order.
typedef SoonAsk = ({
  DateTime at,
  int step,
  String pick,
  bool stale,
  bool sends,
  int? sent,
});

/// How long an [askSoon] mark holds: past it the card shows what it has,
/// as if the answer never came.
const soonFor = Duration(seconds: 30);

/// The [askSoon] marks, for this run only.
final Map<String, SoonAsk> _soon = runMap();

/// Marks [chatId]'s context to be asked as soon as the chat is idle, set
/// before what changes it is sent (an auto-compact [pick], /compact, a
/// model switch: [stale]), so no answer from before it is taken for after.
/// [sends]: the card sends it, and says when with [sentSoon].
void askSoon(
  String chatId, {
  String pick = '',
  bool stale = false,
  bool sends = false,
}) => _soon[chatId] = (
  at: clock(),
  step: ++_step,
  pick: pick,
  stale: stale,
  sends: sends,
  sent: null,
);

/// [chatId]'s command is with the daemon: an answer asked from now is
/// after it.
void sentSoon(String chatId) {
  if (_soon[chatId] case final s?) {
    _soon[chatId] = (
      at: s.at,
      step: s.step,
      pick: s.pick,
      stale: s.stale,
      sends: s.sends,
      sent: ++_step,
    );
  }
}

/// Marks [chatId] to be asked as soon as it's idle when [prompt] is a
/// command that changes what its context holds or where it compacts
/// (`/compact`, `/autocompact`), typed rather than pressed on the card.
void askSoonAfter(String chatId, String prompt) {
  final first = prompt.trimLeft().split(RegExp(r'\s')).first;
  if (first == '/compact' || first == '/autocompact') askSoon(chatId);
}

/// Drops [chatId]'s [askSoon] mark (its send failed).
void dropSoon(String chatId) => _soon.remove(chatId);

/// [chatId]'s [askSoon] mark, while it holds ([soonFor]); null without one.
SoonAsk? askingSoon(String chatId) => switch (_soon[chatId]) {
  final s? when clock().difference(s.at) < soonFor => s,
  _ => null,
};

/// The chats whose context is remembered.
Iterable<String> get rememberedContexts => _known.keys;

/// Forgets [chatId]'s context (the chat is gone).
void forgetContext(String chatId) {
  _asked.remove(chatId);
  _askedModel.remove(chatId);
  _soon.remove(chatId);
  if (_known.remove(chatId) != null) _write();
}

/// Keeps [r] as what fills [chatId]'s context now (only when it has
/// categories with their parts: a markdown-only answer isn't kept).
void rememberContext(String chatId, GetContextUsageResponse r) {
  if (r.categories.isEmpty || !_parted(r.categories)) return;
  _known[chatId] = (
    DateTime.now(),
    GetContextUsageResponse(categories: r.categories),
  );
  final oldest = _known.entries.toList()
    ..sort((a, b) => b.value.$1.compareTo(a.value.$1));
  for (final e in oldest.skip(_keep)) {
    _known.remove(e.key);
  }
  _write();
}

void _write() {
  final file = _file;
  if (file == null) return; // the phone's live in memory only
  try {
    writeWhole(
      file,
      utf8.encode(
        jsonEncode({
          for (final MapEntry(:key, value: (at, r)) in _known.entries)
            key: {
              'at': at.millisecondsSinceEpoch,
              'categories': [
                for (final c in r.categories)
                  {
                    'name': c.name,
                    'tokens': c.tokens.toInt(),
                    'percent': c.percent,
                    'kind': c.kind,
                    'part': c.part,
                  },
              ],
            },
        }),
      ),
    );
  } on Object {
    // Not remembered; the card still has it until the app quits.
  }
}

/// [cs] (what /context said, maybe a turn ago) brought up to [u], the
/// agent's latest usage: what the conversation adds goes to Messages and
/// comes out of Free space, the rest (system prompt, tools, memory,
/// skills) kept as it was. As it was when [u] says nothing or no category
/// is the conversation (its part "messages").
List<ContextCategory> liveCategories(List<ContextCategory> cs, Usage u) {
  final size = u.contextSize.toInt();
  final used = u.contextUsed.toInt();
  if (size == 0 || used == 0 || !cs.any((c) => c.part == 'messages')) {
    return cs;
  }
  bool fixed(ContextCategory c) => c.kind == '' && c.part == '';
  final rest = cs.where(fixed).fold(0, (n, c) => n + c.tokens.toInt());
  final buffer = cs
      .where((c) => c.part == 'buffer')
      .fold(0, (n, c) => n + c.tokens.toInt());
  int now(ContextCategory c) => switch (c) {
    _ when c.part == 'messages' => (used - rest).clamp(0, size),
    _ when c.kind == 'free' => (size - used - buffer).clamp(0, size),
    _ => c.tokens.toInt(),
  };
  return [
    for (final c in cs)
      if (c.kind == 'deferred')
        c
      else
        ContextCategory(
          name: c.name,
          tokens: Int64(now(c)),
          percent: now(c) / size * 100,
          kind: c.kind,
          part: c.part,
        ),
  ];
}

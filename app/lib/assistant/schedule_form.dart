import 'package:connectrpc/connect.dart' show ConnectException;
import 'package:nushi/assistant/assistant.dart';
import 'package:nushi/assistant/schedule_text.dart';
import 'package:nushi/assistant/schedule_words.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart' show GetFileRequest;

/// What Save says when the file changed since the sheet read it.
const changedSinceRead =
    'The file changed since you opened it. Its new text is shown.';

/// What a schedule's sheet edits (ADR 0168): its fields, filled from the
/// schedule's row and its file, which it reads again as the schedules
/// are listed unless the fields hold edits; the daemon's reading of the when as
/// typed; and Save, which writes them only over the file as it was read.
/// On, Run late if missed and Once a day aren't fields: the sheet's
/// switches act at once, as the row's does.
class ScheduleForm extends ChangeNotifier {
  new(this.daemon, this.file) {
    daemon.schedulesSeen.addListener(_listed);
    _listed();
  }

  final Daemon daemon;

  /// The schedule's file name in `schedules/`.
  final String file;

  final name = TextEditingController();
  final when = TextEditingController();
  final task = TextEditingController();
  bool late = false;
  bool onceADay = false;

  /// What its file holds, as last read; null while it's read.
  ScheduleEdit? base;

  /// Why its file couldn't be read; empty when it was.
  String readError = '';

  /// What the daemon said of the when [_checkedWhen]: its words or why
  /// it doesn't read.
  ScheduleSaid? whenSaid;
  var _checkedWhen = '';

  /// What the file said of the fields a write puts, as the sheet last
  /// read or wrote it; null while unread, or when it didn't read.
  (String, String, bool, bool, String)? _said;

  /// Saved, and nothing edited since; why the last Save was refused.
  bool saved = false;
  String saveError = '';

  /// The newest read's and check's numbers: an older answer is dropped.
  var _reads = 0;
  var _checks = 0;
  var _gone = false;

  /// The schedule's row as listed; null once it's gone.
  ScheduleRow? get row =>
      daemon.schedules.value.where((r) => r.file == file).firstOrNull;

  bool get _broken => row?.problem.isNotEmpty ?? false;

  /// The fields as a save, its on as it stands: the row's, or for a file
  /// that doesn't read, what it says.
  ScheduleEdit get edit => ScheduleEdit(
    file: file,
    name: name.text.trim(),
    when: when.text.trim(),
    task: task.text,
    on: _broken ? (base?.on ?? false) : (row?.on ?? false),
    late: late,
    onceADay: onceADay,
  );

  /// Whether a field differs from the file.
  bool get dirty {
    final b = base;
    if (b == null) return false;
    final e = edit;
    return e.name != b.name ||
        e.when != b.when ||
        e.task != b.task ||
        e.late != b.late ||
        e.onceADay != b.onceADay;
  }

  /// Whether the when as typed now reads, as the daemon last said.
  bool get whenReads =>
      _checkedWhen == when.text.trim() &&
      whenSaid?.tone != ScheduleTone.crashed;

  /// Why Save can't be pressed now; null when it can.
  String? get saveWhy {
    if (base == null) return 'Its file is still being read.';
    if (readError.isNotEmpty) return "Its file didn't load. Open it in Files.";
    if (!dirty) return 'Nothing changed yet.';
    if (name.text.trim().isEmpty) return 'The name is empty.';
    if (!whenReads) return 'Fix the when first.';
    return null;
  }

  @override
  void dispose() {
    _gone = true;
    daemon.schedulesSeen.removeListener(_listed);
    name.dispose();
    when.dispose();
    task.dispose();
    super.dispose();
  }

  void _changed() {
    if (!_gone) notifyListeners();
  }

  /// Reads its file again as the schedules are listed (a save, a run, the
  /// agent's edit, one to its task alone, which leaves its row as it
  /// was), unless the fields hold edits of the user's.
  void _listed() {
    final r = row;
    if (r == null || dirty) return;
    _read(r).ignore();
  }

  /// Reads [r]'s file and fills the fields from it.
  Future<void> _read(ScheduleRow r) async {
    final asked = ++_reads;
    final got = await _fetch(r.file);
    if (_gone || asked != _reads) return;
    _fill(r, got, keep: dirty);
  }

  /// The file's text, or why it can't be read.
  Future<({String text, String error})> _fetch(String file) async {
    final path = 'schedules/$file';
    try {
      final f = (await daemon.client.getFile(
        GetFileRequest(folder: daemon.assistant.value?.home ?? '', path: path),
      )).file;
      return (
        text: f.newText,
        error: f.skipped.isEmpty ? '' : "Can't read $path: ${f.skipped}.",
      );
    } on ConnectException catch (e) {
      return (text: '', error: "Can't read $path: ${e.message}");
    }
  }

  /// Takes [got] as the file's: a file that reads fills the fields from
  /// its row and its task, one that doesn't from what it holds; [keep]
  /// leaves typed edits in place.
  void _fill(
    ScheduleRow r,
    ({String text, String error}) got, {
    required bool keep,
  }) {
    final said = ScheduleText.of(got.text);
    final broken = r.problem.isNotEmpty;
    base = ScheduleEdit(
      file: r.file,
      name: broken && said.name.isNotEmpty ? said.name : r.name,
      when: broken ? said.when : r.when,
      task: said.task,
      on: broken ? said.on : r.on,
      late: broken ? said.late : r.late,
      onceADay: broken ? said.onceADay : r.onceADay,
    );
    readError = got.error;
    _said = got.error.isEmpty ? _written(got.text) : null;
    if (!keep) {
      // Only what differs: setting a field's text moves its caret.
      _set(name, base!.name);
      _set(when, base!.when);
      _set(task, base!.task);
      late = base!.late;
      onceADay = base!.onceADay;
      whenSaid = broken ? null : whenWords(r);
      _checkedWhen = broken ? '' : base!.when;
    }
    _changed();
    if (broken && !keep) check().ignore();
  }

  static void _set(TextEditingController field, String text) {
    if (field.text != text) field.text = text;
  }

  /// What a write would put over in [text]: its name, when, late, once
  /// a day and task. On is left out: its switch writes at once and the
  /// sheet saves the row's.
  static (String, String, bool, bool, String) _written(String text) {
    final s = ScheduleText.of(text);
    return (s.name, s.when, s.late, s.onceADay, s.task);
  }

  /// Whether the file still says what the sheet read or last wrote. When
  /// it doesn't (the agent, or an editor, changed it), the fields take
  /// its new text, what was typed going, and [saveError] says so; nothing
  /// is written over a change the sheet hasn't shown. A file that can't
  /// be read now (the daemon away) says nothing of a change: [saveError]
  /// says why, and what was typed stays.
  Future<bool> _stillAsRead() async {
    final got = await _fetch(file);
    if (_gone) return false;
    if (got.error.isNotEmpty) {
      saveError = got.error;
      _changed();
      return false;
    }
    if (_written(got.text) == _said) return true;
    final r = row;
    if (r != null) {
      ++_reads; // an older read's answer is dropped
      _fill(r, got, keep: false);
    }
    saveError = changedSinceRead;
    _changed();
    return false;
  }

  /// After a write of the sheet's own: what the file says now, for the
  /// next write's check.
  Future<void> _wrote() async {
    final got = await _fetch(file);
    if (!_gone && got.error.isEmpty) _said = _written(got.text);
  }

  /// A field was edited: the "Saved" line and a refusal go.
  void edited() {
    saved = false;
    saveError = '';
    _changed();
  }

  /// The when was edited: asked how it reads.
  void whenEdited() {
    edited();
    check().ignore();
  }

  /// Whether Run late if missed can be switched now: its file read, and
  /// read whole, so a write keeps its task.
  bool get lateSwitches => base != null && readError.isEmpty && !_broken;

  /// Whether Once a day can be switched now: as [lateSwitches], from a
  /// daemon that reads the line.
  bool get onceSwitches => lateSwitches && daemon.hasOnceADay;

  /// Run late if missed was switched: written at once, as On is (see
  /// [_switchTo]).
  Future<void> lateTo({required bool on}) => _switchTo(late: on);

  /// Once a day was switched: written at once, as On is (see
  /// [_switchTo]).
  Future<void> onceTo({required bool on}) => _switchTo(onceADay: on);

  /// Writes the switch given, [late] or [onceADay], at once, with the
  /// file's other fields as last read, so the switch never shows what the
  /// file doesn't say, and typed edits stay for Save. A refusal throws,
  /// for the switch to show.
  Future<void> _switchTo({bool? late, bool? onceADay}) async {
    if (base == null || !lateSwitches) return;
    saveError = '';
    _changed();
    if (!await _stillAsRead()) return;
    final b = base;
    if (b == null) return;
    final e = ScheduleEdit(
      file: file,
      name: b.name,
      when: b.when,
      task: b.task,
      on: edit.on,
      late: late ?? b.late,
      onceADay: onceADay ?? b.onceADay,
    );
    await daemon.saveSchedule(e);
    if (_gone) return;
    base = e;
    this.late = e.late;
    this.onceADay = e.onceADay;
    _changed();
    await _wrote();
  }

  /// Asks the daemon how the when as typed reads, writing nothing.
  Future<void> check() async {
    final asked = ++_checks;
    final e = edit;
    ScheduleSaid said;
    try {
      final r = await daemon.saveSchedule(e, checkOnly: true);
      said = r.problem.isNotEmpty
          ? (words: r.problem, tone: ScheduleTone.crashed)
          : (words: r.words, tone: ScheduleTone.plain);
    } on ConnectException catch (x) {
      said = (words: x.message, tone: ScheduleTone.crashed);
    }
    if (_gone || asked != _checks) return;
    whenSaid = said;
    _checkedWhen = e.when;
    _changed();
  }

  /// Writes the fields to the file; a refusal is kept in [saveError] in
  /// the daemon's words, and a save that went sets [saved].
  Future<void> save() async {
    final e = edit;
    saveError = '';
    _changed();
    if (!await _stillAsRead()) return;
    try {
      await daemon.saveSchedule(e);
    } on ConnectException catch (x) {
      saveError = x.message;
      _changed();
      return;
    }
    base = e;
    saved = true;
    _changed();
    await _wrote();
  }
}

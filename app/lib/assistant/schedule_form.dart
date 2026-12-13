import 'package:connectrpc/connect.dart' show ConnectException;
import 'package:nushi/assistant/assistant.dart';
import 'package:nushi/assistant/schedule_text.dart';
import 'package:nushi/assistant/schedule_words.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart' show GetFileRequest;

/// What a schedule's sheet edits (ADR 0168): its fields, filled from the
/// schedule's row and its file, which it reads again as the row changes
/// unless the fields hold edits; the daemon's reading of the when as
/// typed; and Save, which writes them. On and Run late if missed aren't
/// fields: the sheet's switches act at once, as the row's does.
class ScheduleForm extends ChangeNotifier {
  new(this.daemon, this.file) {
    daemon.schedules.addListener(_rowChanged);
    _rowChanged();
  }

  final Daemon daemon;

  /// The schedule's file name in `schedules/`.
  final String file;

  final name = TextEditingController();
  final when = TextEditingController();
  final task = TextEditingController();
  bool late = false;

  /// What its file holds, as last read; null while it's read.
  ScheduleEdit? base;

  /// Why its file couldn't be read; empty when it was.
  String readError = '';

  /// What the daemon said of the when [_checkedWhen]: its words or why
  /// it doesn't read.
  ScheduleSaid? whenSaid;
  var _checkedWhen = '';

  /// Saved, and nothing edited since; why the last Save was refused.
  bool saved = false;
  String saveError = '';

  /// The row the fields were last filled for, and the newest read's and
  /// check's numbers: an older answer is dropped.
  ScheduleRow? _seen;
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
  );

  /// Whether a field differs from the file.
  bool get dirty {
    final b = base;
    if (b == null) return false;
    final e = edit;
    return e.name != b.name ||
        e.when != b.when ||
        e.task != b.task ||
        e.late != b.late;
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
    daemon.schedules.removeListener(_rowChanged);
    name.dispose();
    when.dispose();
    task.dispose();
    super.dispose();
  }

  void _changed() {
    if (!_gone) notifyListeners();
  }

  /// Reads its file again as its row changes (a save, the agent's edit,
  /// a run), unless the fields hold edits of the user's.
  void _rowChanged() {
    final r = row;
    if (r == null || r == _seen) return;
    _seen = r;
    if (dirty) return;
    _read(r).ignore();
  }

  /// Reads [r]'s file and fills the fields from it: a file that reads
  /// from its row and its task, one that doesn't from what it holds.
  Future<void> _read(ScheduleRow r) async {
    final asked = ++_reads;
    final path = 'schedules/${r.file}';
    var text = '';
    var error = '';
    try {
      final f = (await daemon.client.getFile(
        GetFileRequest(folder: daemon.assistant.value?.home ?? '', path: path),
      )).file;
      if (f.skipped.isNotEmpty) error = "Can't read $path: ${f.skipped}.";
      text = f.newText;
    } on ConnectException catch (e) {
      error = "Can't read $path: ${e.message}";
    }
    if (_gone || asked != _reads) return;
    final said = ScheduleText.of(text);
    final broken = r.problem.isNotEmpty;
    final keep = dirty;
    base = ScheduleEdit(
      file: r.file,
      name: broken && said.name.isNotEmpty ? said.name : r.name,
      when: broken ? said.when : r.when,
      task: said.task,
      on: broken ? said.on : r.on,
      late: broken ? said.late : r.late,
    );
    readError = error;
    if (!keep) {
      name.text = base!.name;
      when.text = base!.when;
      task.text = base!.task;
      late = base!.late;
      whenSaid = broken ? null : whenWords(r);
      _checkedWhen = broken ? '' : base!.when;
    }
    _changed();
    if (broken && !keep) check().ignore();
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

  /// Run late if missed was switched: written at once, as On is, with the
  /// file's other fields as last read, so the switch never shows what the
  /// file doesn't say, and typed edits stay for Save. A refusal throws,
  /// for the switch to show.
  Future<void> lateTo({required bool on}) async {
    final b = base;
    if (b == null || !lateSwitches) return;
    final e = ScheduleEdit(
      file: file,
      name: b.name,
      when: b.when,
      task: b.task,
      on: edit.on,
      late: on,
    );
    await daemon.saveSchedule(e);
    if (_gone) return;
    base = e;
    late = on;
    _changed();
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
  }
}

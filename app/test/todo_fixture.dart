import 'package:nushi/gen/nushi/v1/nushi.pb.dart';

import 'fake_daemon.dart';
import 'fake_todo.dart';

export 'fake_todo.dart' show todoFixtureDay;

// The assistant's To do list's invented data (a bakery and a garden), for
// FakeDaemon's list (fake_todo.dart): a Thursday morning, 29 Oct 2026,
// with an item in every state the To do page shows.

/// The project chat an item came from ([todoInEveryState]'s coupons).
const couponsChat = 'c-coupons';

/// [d] with [todoInEveryState] on its list and the day's question.
FakeDaemon withTodo(FakeDaemon d, {bool question = true}) {
  d.todoEntries = todoInEveryState();
  if (question) {
    final binders = d.todoEntries.firstWhere(
      (e) => e.text == 'Sort the old recipe binders',
    );
    d.todoQuestion = TodoQuestion(
      index: binders.index,
      line: binders.line,
      text: binders.text,
      since: '2026-09-30',
      words:
          '“Sort the old recipe binders” has waited four weeks. '
          'Still want it?',
    );
  }
  return d;
}

/// The list in the page's order: three picks with first steps, Next with
/// two late items, one from a project chat and one with a result, two
/// waiting, a snoozed item and two for Someday, and two done.
List<TodoEntry> todoInEveryState() {
  var i = 1;
  TodoEntry item(
    String text,
    String group, {
    String due = '',
    String step = '',
    String from = 'me 2026-10-20',
    String today = '',
    String waiting = '',
    String snooze = '',
    bool someday = false,
    bool done = false,
    String doneOn = '',
    String note = '',
    String result = '',
    String resultOn = '',
    String project = '',
    String fromChat = '',
    String fromTitle = '',
  }) => TodoEntry(
    index: i++,
    line: '- [${done ? 'x' : ' '}] $text',
    text: text,
    group: group,
    due: due,
    step: step,
    from: from,
    today: today,
    waiting: waiting,
    snooze: snooze,
    someday: someday,
    done: done,
    doneOn: doneOn,
    note: note,
    result: result,
    resultOn: resultOn,
    project: project,
    projectFolder: project.isEmpty ? '' : '/Users/me/code/$project',
    fromChat: fromChat,
    fromTitle: fromTitle,
    overdue: due.isNotEmpty && due.compareTo(todoFixtureDay) < 0,
  );
  return [
    item(
      'Send Rosa the sourdough order numbers',
      'today',
      due: todoFixtureDay,
      step: 'open the November order sheet',
      today: todoFixtureDay,
      from: 'chat 2026-10-26',
    ),
    item(
      'Book the oven service for next week',
      'today',
      step: "find Theo's number in last spring's mail",
      today: todoFixtureDay,
    ),
    item(
      'Draft the spring menu card',
      'today',
      due: '2026-11-02',
      step: 'list the five breads that sold best',
      today: todoFixtureDay,
      from: 'assistant 2026-10-24',
    ),
    item('Pay the flour invoice', 'next', due: '2026-10-27'),
    item(
      'Renew the market stall permit',
      'next',
      due: '2026-10-26',
      step: "find last year's permit number in mail",
      from: 'me 2026-10-12',
      note: 'todo/2026-10-12-renew-the-market-stall.md',
      result:
          'The council form needs the stall number. It is on last '
          "year's permit, which isn't in the mail.",
      resultOn: '2026-10-27',
    ),
    item(
      'Fix the coupon rounding on the bakery site',
      'next',
      due: '2026-10-30',
      from: 'chat "Checkout coupons" 2026-10-27',
      project: 'bakery-site',
      fromChat: couponsChat,
      fromTitle: 'Checkout coupons',
      note: 'todo/2026-10-27-fix-the-coupon-rounding.md',
    ),
    item('Order 20 kg of rye flour', 'next', due: '2026-10-31'),
    item('Sort the old recipe binders', 'next', from: 'me 2026-09-30'),
    item('Window box quote from the garden centre', 'waiting', waiting: 'Ivy'),
    item('Signed copy of the new lease', 'waiting', waiting: 'the landlord'),
    item('Order seed trays for spring', 'later', snooze: '2026-11-02'),
    item('Try a rye starter', 'later', someday: true),
    item('Repaint the shop door', 'later', someday: true),
    item('Change the egg supplier', 'done', done: true, doneOn: '2026-10-28'),
    item('Calibrate the scales', 'done', done: true, doneOn: '2026-10-27'),
  ];
}

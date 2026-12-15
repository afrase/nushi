import 'package:nushi/gen/nushi/v1/nushi.pb.dart';

import 'fake_daemon.dart';
import 'fake_todo.dart';

export 'fake_todo.dart' show todoFixtureDay;

// The assistant's To do list's invented data (a bakery and a garden), for
// FakeDaemon's list (fake_todo.dart): a Thursday morning, 29 Oct 2026,
// with an item in every state the To do page shows.

/// The project chat an item came from ([todoInEveryState]'s coupons).
const couponsChat = 'c-coupons';

/// [d] with [todoInEveryState] on its list.
FakeDaemon withTodo(FakeDaemon d) => d..todoEntries = todoInEveryState();

/// The list in the page's order, as the daemon lists it: the open items
/// by due date (two late ones first, one with a note, one from a project
/// chat), then the undated by their `from` date; two waiting, three for
/// Someday, and two done.
List<TodoEntry> todoInEveryState() {
  var i = 1;
  TodoEntry item(
    String text,
    String group, {
    String due = '',
    String from = 'me 2026-10-20',
    String waiting = '',
    bool someday = false,
    bool done = false,
    String doneOn = '',
    String note = '',
    String project = '',
    String fromChat = '',
    String fromTitle = '',
  }) => TodoEntry(
    index: i++,
    line: '- [${done ? 'x' : ' '}] $text',
    text: text,
    group: group,
    due: due,
    from: from,
    waiting: waiting,
    someday: someday,
    done: done,
    doneOn: doneOn,
    note: note,
    project: project,
    projectFolder: project.isEmpty ? '' : '/Users/me/code/$project',
    fromChat: fromChat,
    fromTitle: fromTitle,
    overdue: due.isNotEmpty && due.compareTo(todoFixtureDay) < 0,
  );
  return [
    item(
      'Renew the market stall permit',
      'next',
      due: '2026-10-26',
      from: 'me 2026-10-12',
      note: 'todo/2026-10-12-renew-the-market-stall.md',
    ),
    item('Pay the flour invoice', 'next', due: '2026-10-27'),
    item(
      'Send Rosa the sourdough order numbers',
      'next',
      due: todoFixtureDay,
      from: 'chat 2026-10-26',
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
    item(
      'Draft the spring menu card',
      'next',
      due: '2026-11-02',
      from: 'assistant 2026-10-24',
    ),
    item('Sort the old recipe binders', 'next', from: 'me 2026-09-30'),
    item('Book the oven service for next week', 'next'),
    item('Window box quote from the garden centre', 'waiting', waiting: 'Ivy'),
    item('Signed copy of the new lease', 'waiting', waiting: 'the landlord'),
    item('Order seed trays for spring', 'later', someday: true),
    item('Try a rye starter', 'later', someday: true),
    item('Repaint the shop door', 'later', someday: true),
    item('Change the egg supplier', 'done', done: true, doneOn: '2026-10-28'),
    item('Calibrate the scales', 'done', done: true, doneOn: '2026-10-27'),
  ];
}

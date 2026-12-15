import 'dart:async';

import 'package:connectrpc/connect.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart' as pb;

import 'assistant_fixture.dart';
import 'fake_daemon.dart';
import 'harness.dart';
import 'todo_fixture.dart';

// The To do list the daemon holds (Daemon.todo): listed as the assistant
// comes on and on each todo_changed, one listing at a time, a write's
// answer never put back by an older listing, dropped as the assistant
// goes off, and never asked of a daemon without it or from the phone.

FakeDaemon _fake() =>
    withTodo(withAssistant(FakeDaemon([chat('c', 'claude', 'Prune')])));

/// Lets the app's calls and the events they bring settle.
Future<void> _settle(WidgetTester tester) async {
  for (var i = 0; i < 6; i++) {
    await tester.pump();
  }
}

void main() {
  testWidgets('listed as the assistant is on; again on todo_changed', (
    tester,
  ) async {
    final fake = _fake();
    final d = await fake.connect(tester);
    await _settle(tester);
    final all = todoInEveryState().length;
    expect(d.todo.list?.entries, hasLength(all));
    expect(d.todo.list?.day, todoFixtureDay);
    expect(fake.todoLists, 1);
    fake.todoEntries.removeAt(0);
    fake.sendTodoChanged();
    await _settle(tester);
    expect(fake.todoLists, 2);
    expect(d.todo.list?.entries, hasLength(all - 1));
    expect(d.todo.byWrite, isFalse);
    await closeView(tester, d);
  });

  testWidgets('dropped as it goes off, listed again as it comes on', (
    tester,
  ) async {
    final fake = _fake();
    final d = await fake.connect(tester);
    await _settle(tester);
    fake
      ..assistantOff()
      ..sendAssistant();
    await _settle(tester);
    expect(d.todo.list, isNull);
    final lists = fake.todoLists;
    fake
      ..assistantOn()
      ..sendAssistant();
    await _settle(tester);
    expect(fake.todoLists, lists + 1);
    expect(d.todo.list?.entries, hasLength(todoInEveryState().length));
    await closeView(tester, d);
  });

  testWidgets('one listing at a time, once more for a change during it', (
    tester,
  ) async {
    final fake = _fake();
    final d = await fake.connect(tester);
    await _settle(tester);
    final gate = Completer<void>();
    fake.answer = (input) => input is pb.ListTodoRequest
        ? gate.future.then((_) => fake.answerTodo(input))
        : null;
    final before = fake.todoLists;
    for (var i = 0; i < 3; i++) {
      fake.sendTodoChanged();
    }
    await _settle(tester);
    gate.complete();
    await _settle(tester);
    expect(fake.todoLists, before + 2);
    await closeView(tester, d);
  });

  testWidgets('a write takes its answer; a listing asked before it '
      'doesn’t put the older list back', (tester) async {
    final fake = _fake();
    final d = await fake.connect(tester);
    await _settle(tester);
    final old = fake.todoList();
    final gate = Completer<void>();
    // The first listing answers late with the list before the add.
    var held = true;
    fake
      ..answer = (input) {
        if (input is! pb.ListTodoRequest || !held) return null;
        held = false;
        return gate.future.then((_) => old);
      }
      ..sendTodoChanged();
    await _settle(tester);
    final a = await d.todo.add('Ask Ivy about Saturday cover');
    expect(a.duplicate, isFalse);
    expect(d.todo.byWrite, isTrue);
    gate.complete();
    await _settle(tester);
    expect(
      d.todo.list!.entries.map((e) => e.text),
      contains('Ask Ivy about Saturday cover'),
    );
    await closeView(tester, d);
  });

  testWidgets('two writes out at once: the older answer coming last '
      'is not taken, and the list is listed once more after both', (
    tester,
  ) async {
    final fake = _fake();
    final d = await fake.connect(tester);
    await _settle(tester);
    final first = Completer<void>();
    var held = true;
    fake.answer = (input) {
      if (input is! pb.ChangeTodoRequest) return null;
      final answer = fake.answerTodo(input);
      if (!held) return answer;
      held = false;
      return first.future.then((_) => answer);
    };
    final older = d.todo.change(d.todo.list!.entries.first, 'tick');
    await _settle(tester);
    final newer = d.todo.change(d.todo.list!.entries[1], 'tick');
    await newer;
    final taken = d.todo.list;
    final lists = fake.todoLists;
    first.complete();
    await older;
    expect(identical(d.todo.list, taken), isTrue);
    await _settle(tester);
    expect(fake.todoLists, lists + 1);
    await closeView(tester, d);
  });

  testWidgets('a failed listing keeps its words; the next clears them', (
    tester,
  ) async {
    final fake = _fake()
      ..todoFails = ConnectException(Code.unavailable, 'No answer');
    final d = await fake.connect(tester);
    await _settle(tester);
    expect(d.todo.error, 'No answer');
    expect(d.todo.list, isNull);
    await d.todo.refresh();
    expect(d.todo.error, isEmpty);
    expect(d.todo.list, isNotNull);
    await closeView(tester, d);
  });

  testWidgets('a daemon below API 173 is asked nothing', (tester) async {
    final fake = _fake()..api = todoApi - 1;
    final d = await fake.connect(tester);
    await _settle(tester);
    expect(fake.todoLists, 0);
    expect(d.todo.list, isNull);
    await closeView(tester, d);
  });

  testWidgets('the phone lists nothing', (tester) async {
    final fake = _fake();
    final phone = await startPhone(tester, fake, still: true);
    expect(fake.todoLists, 0);
    await endPhone(tester, phone);
  });
}

part of 'daemon.dart';

/// What AddTodo answered: the list after it, the added item's `index`
/// (with `duplicate`, the open item's that has the same text: nothing was
/// added), and the add's id for an Undo.
typedef TodoAdded = ({TodoList list, int index, String undo, bool duplicate});

/// What ChangeTodo answered: the list after the change (or as it is now
/// when refused), the change's id for an Undo, whether it was refused
/// because the item isn't as listed any more (`changed`), and any other
/// refusal in words.
typedef TodoChanged = ({
  TodoList list,
  String undo,
  bool changed,
  String refused,
});

/// What OpenTodoFocus answered: the focus chat's id, whether it is a fresh
/// one though an archived one was there (`picked`: it picks up from the
/// item's notes), whether nothing opened because the item isn't as listed
/// any more (`changed`), and the list as it stands.
typedef TodoFocused = ({
  String chatId,
  bool picked,
  bool changed,
  TodoList list,
});

/// The assistant's To do list's calls (ListTodo, AddTodo, ChangeTodo; API
/// 173): the Mac's only. Only the daemon reads and writes TODO.md; the app
/// shows what it answers ([Daemon.todo] holds the listing).
extension DaemonTodo on Daemon {
  /// Whether the To do page, its card and its count show: on the Mac,
  /// from a daemon with [todoApi].
  bool get showsTodo => !remote && hasTodo;

  /// The assistant's pages its header offers: To do only where it shows.
  List<AssistantPage> get assistantPages => [
    for (final p in AssistantPage.values)
      if (p != AssistantPage.todo || showsTodo) p,
  ];

  /// The page [page] shows as: To do where it doesn't show is Today (a
  /// relaunch onto it from an older daemon, or on the phone).
  AssistantPage shownPage(AssistantPage page) =>
      page == AssistantPage.todo && !showsTodo ? AssistantPage.today : page;

  /// The list as it stands.
  Future<TodoList> listTodo() async =>
      TodoList(await client.listTodo(ListTodoRequest()));

  /// Adds [text] at the end of the list's To do part.
  Future<TodoAdded> addTodo(String text) async {
    final r = await client.addTodo(AddTodoRequest(text: text));
    return (
      list: TodoList(r.list),
      index: r.index,
      undo: r.undo,
      duplicate: r.duplicate,
    );
  }

  /// Changes the item at [index], whose line was [line] in the list of
  /// [version], by [op] with [value]; [question] says it answers the
  /// day's stale question. A pick, Not now and an Undo name no item.
  Future<TodoChanged> changeTodo({
    required String op,
    String version = '',
    int index = 0,
    String line = '',
    String value = '',
    bool question = false,
  }) async {
    final r = await client.changeTodo(
      ChangeTodoRequest(
        version: version,
        index: index,
        line: line,
        op: op,
        value: value,
        question: question,
      ),
    );
    return (
      list: TodoList(r.list),
      undo: r.undo,
      changed: r.changed,
      refused: r.refused,
    );
  }

  /// Gives an item its focus chat (OpenTodoFocus): the item as listed in
  /// [version] at [index] as [line], or by [note] alone (a notice's
  /// Open); [doIt] starts it on the item.
  Future<TodoFocused> openTodoFocus({
    String version = '',
    int index = 0,
    String line = '',
    String note = '',
    bool doIt = false,
  }) async {
    final r = await client.openTodoFocus(
      OpenTodoFocusRequest(
        version: version,
        index: index,
        line: line,
        note: note,
        do_5: doIt,
      ),
    );
    return (
      chatId: r.chatId,
      picked: r.picked,
      changed: r.changed,
      list: TodoList(r.list),
    );
  }
}

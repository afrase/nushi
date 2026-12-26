import 'package:nushi/chats/chat.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';

/// The permissions and questions that waited as a chat's screen on the
/// phone first showed its transcript ([ids]; null until it has). Any other
/// comes to a screen that is being read, maybe under a finger, and its
/// buttons start deaf to one (`Settled.came`), however it came: said live,
/// in the snapshot after a lost connection, over a prompt that waited
/// longer, or first in an empty chat. That is more than what rises in
/// (`Arriving`), which leaves out what a load brings.
class OpenedAsks extends InheritedWidget {
  const new({required this.ids, required super.child, super.key});

  final Set<String>? ids;

  /// Those waiting in [chat] now.
  static Set<String> of(ChatState chat) => {
    for (final it in chat.withRunning)
      if (it.status == 'pending' &&
          (it.kind == ItemKind.ITEM_KIND_PERMISSION ||
              it.kind == ItemKind.ITEM_KIND_QUESTION))
        it.id,
  };

  /// Whether the prompt [id] came after that; never off the phone's chat
  /// screen.
  static bool came(BuildContext context, String id) {
    final ids = context.getInheritedWidgetOfExactType<OpenedAsks>()?.ids;
    return ids != null && !ids.contains(id);
  }

  @override
  bool updateShouldNotify(OpenedAsks old) => false; // read as buttons come
}

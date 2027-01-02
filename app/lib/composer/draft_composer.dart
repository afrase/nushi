import 'package:flutter/services.dart' show KeyUpEvent;
import 'package:nushi/agents/agent_mark.dart';
import 'package:nushi/agents/agents.dart';
import 'package:nushi/composer/code_box_keys.dart';
import 'package:nushi/composer/composer_card.dart';
import 'package:nushi/composer/composer_field.dart';
import 'package:nushi/composer/composer_parts.dart' show enterKey;
import 'package:nushi/composer/draft.dart';
import 'package:nushi/composer/draft_cards.dart';
import 'package:nushi/composer/draft_pickers.dart';
import 'package:nushi/composer/file_cards.dart' show FileCard;
import 'package:nushi/composer/local_drafts.dart';
import 'package:nushi/controls/folder_button.dart' show folderParts;
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/images/image_ref.dart' show imageFailedText;
import 'package:nushi/motion/grow.dart';
import 'package:nushi/settings/settings.dart' show chatFullWidth;
import 'package:nushi/theme/theme.dart';
import 'package:nushi/transcript/chat_column.dart' show chatSides;
import 'package:nushi/worktrees/worktree.dart' show worktreeIcon;

/// The centered desktop composer for a local draft (ADR 0062).
///
/// [local] owns the text and selection so they survive navigation.
/// `DesktopDrafts` saves edits even after the user leaves this view.
///
/// This editor has no Send action. Enter starts a new line, and `/`, `@`
/// and `!` are plain text.
///
/// By default, the box takes focus only if nothing else has it. Call
/// [Draft.askFocus] to move focus here even from another field. If the
/// box isn't mounted yet, it takes focus when it opens.
class DraftComposer extends StatefulWidget {
  /// Each draft gets its own field and focus node.
  new(this.local, {this.daemon}) : super(key: ValueKey(local.id));

  final LocalDraft local;

  /// Supplies options for [DraftPickers]. Closing either menu returns focus
  /// to the message box. Without a daemon, the row shows only the agent's
  /// mark and name.
  final Daemon? daemon;

  @override
  State<DraftComposer> createState() => _DraftComposerState();
}

class _DraftComposerState extends State<DraftComposer> {
  late final LocalDraft _local = widget.local;
  late final Draft _draft = _local.draft;
  final _focus = FocusNode();

  /// Changes that rebuild the pane. The field listens to text edits separately.
  late final _shown = Listenable.merge([
    _draft.files,
    _draft.images,
    _local.missingImages,
    _local.folder,
    _local.worktree,
    _local.agent,
    agentList, // The agent’s display name can change independently of its ID.
    chatFullWidth,
  ]);

  @override
  void initState() {
    super.initState();
    _draft.text
      ..drawsBoxes = true
      ..rowAbove = _rowAbove;
    _draft.focusBox = _takeFocus;
    if (_draft.takeFocusAsked()) _focus.requestFocus();
  }

  @override
  void dispose() {
    // Keep any callbacks a newer view has installed on this draft.
    if (_draft.focusBox == _takeFocus) _draft.focusBox = null;
    if (_draft.text.rowAbove == _rowAbove) _draft.text.rowAbove = null;
    _focus.dispose();
    super.dispose();
  }

  void _takeFocus() => _focus.requestFocus();

  void _menuClosed() {
    if (mounted) _takeFocus();
  }

  EditableTextState? _editable() => editableOn(_focus);

  bool? _rowAbove(int at, Offset point) =>
      aboveCaretRow(_editable(), at, point);

  KeyEventResult _onKey(FocusNode _, KeyEvent e) {
    if (e is KeyUpEvent) return KeyEventResult.ignored;
    final text = _draft.text;
    return codeBoxKey(e, text, field: _editable, sends: false) ??
        enterKey(e, text, null);
  }

  @override
  Widget build(BuildContext context) => ListenableBuilder(
    listenable: _shown,
    builder: (context, _) => LayoutBuilder(
      // Scroll the pane if the attachments and editor exceed its height.
      builder: (context, pane) => SingleChildScrollView(
        child: ConstrainedBox(
          constraints: BoxConstraints(minHeight: pane.maxHeight),
          child: Center(
            child: Padding(
              padding:
                  chatSides(context, pane.maxWidth) +
                  const EdgeInsets.symmetric(vertical: NushiTheme.gutter),
              child: Column(
                mainAxisSize: MainAxisSize.min,
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  _card(context),
                  const SizedBox(height: 10),
                  _destination(context),
                ],
              ),
            ),
          ),
        ),
      ),
    ),
  );

  Widget _card(BuildContext context) {
    final agent = _local.agent.value;
    final missing = _local.missingImages.value;
    final attached =
        _draft.files.value.isNotEmpty ||
        _draft.images.cardCount > 0 ||
        missing.isNotEmpty;
    return BoxCard(
      edits: 0,
      focus: _focus,
      command: false,
      roomy: true,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          GrowLine(
            child: attached
                ? Padding(
                    padding: AttachedCards.inBox,
                    child: AttachedCards(
                      _draft,
                      after: [for (final _ in missing) const _MissingImage()],
                    ),
                  )
                : null,
          ),
          ...roomyRows(
            Focus(
              onKeyEvent: _onKey,
              skipTraversal: true,
              child: ComposerField(
                text: _draft.text,
                focus: _focus,
                hint: agent.isEmpty
                    ? 'Write a message'
                    : 'Message ${agentTitle(agent)}',
                roomy: true,
              ),
            ),
            _agentRow(context, agent),
          ),
        ],
      ),
    );
  }

  /// Reserve the row so the text stays in place as options load.
  Widget _agentRow(BuildContext context, String agent) {
    final theme = NushiTheme.of(context);
    final daemon = widget.daemon;
    return ConstrainedBox(
      constraints: const BoxConstraints(minHeight: PillButton.height),
      child: daemon != null
          ? DraftPickers(daemon: daemon, local: _local, onClose: _menuClosed)
          : Padding(
              padding: const EdgeInsets.symmetric(horizontal: 6),
              child: agent.isEmpty
                  ? null
                  : _named(
                      AgentMark(agent),
                      agentTitle(agent),
                      theme.ui(theme.t.textSecondary, size: 13),
                    ),
            ),
    );
  }

  /// The folder and requested worktree, in the same position as `NewChatBar`.
  Widget _destination(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final folder = _local.folder.value;
    return Padding(
      padding: const EdgeInsets.symmetric(horizontal: 6, vertical: 3),
      child: Wrap(
        spacing: 12,
        runSpacing: 6,
        children: [
          _named(
            Icon(Icons.folder_outlined, size: 14, color: t.textSecondary),
            folderParts(folder, scratch: folder.isEmpty).$1,
            theme.ui(t.text, size: 12, weight: FontWeight.w500),
          ),
          if (_local.worktree.value)
            _named(
              Icon(worktreeIcon, size: 12, color: t.textSecondary),
              'New worktree',
              theme.ui(t.textSecondary, size: 12),
            ),
        ],
      ),
    );
  }

  /// Wrap long names beside the [mark].
  Widget _named(Widget mark, String name, TextStyle style) => Row(
    mainAxisSize: MainAxisSize.min,
    spacing: 6,
    children: [
      mark,
      Flexible(child: Text(name, style: style)),
    ],
  );
}

/// One card per image the store couldn't restore ([LocalDraft.missingImages]).
/// The draft keeps the reference in case the file is available at next launch.
class _MissingImage extends StatelessWidget {
  const new();

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    return Container(
      constraints: const BoxConstraints(minHeight: FileCard.height),
      padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 6),
      decoration: BoxDecoration(
        color: t.lifted,
        borderRadius: BorderRadius.circular(NushiTheme.card),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        spacing: 8,
        children: [
          Icon(Icons.broken_image_outlined, size: 16, color: t.crashed),
          Flexible(
            child: Text(imageFailedText, style: theme.ui(t.text, size: 12)),
          ),
        ],
      ),
    );
  }
}

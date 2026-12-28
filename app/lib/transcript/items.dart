import 'dart:math' show min;

import 'package:nushi/agents/agents.dart';
import 'package:nushi/chats/chat.dart';
import 'package:nushi/chats/move_here.dart';
import 'package:nushi/chats/rewind.dart';
import 'package:nushi/chats/sign_in.dart';
import 'package:nushi/composer/draft.dart';
import 'package:nushi/composer/file_cards.dart';
import 'package:nushi/composer/replies.dart';
import 'package:nushi/controls/folder_button.dart';
import 'package:nushi/controls/loading.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/images/chat_images.dart';
import 'package:nushi/images/images.dart';
import 'package:nushi/keys/vim_chat_keys.dart';
import 'package:nushi/tasks/workflow_card.dart';
import 'package:nushi/tasks/workflows.dart';
import 'package:nushi/theme/theme.dart';
import 'package:nushi/transcript/cards.dart';
import 'package:nushi/transcript/chat_tools.dart';
import 'package:nushi/transcript/file_links.dart';
import 'package:nushi/transcript/findings.dart';
import 'package:nushi/transcript/findings_card.dart';
import 'package:nushi/transcript/from_chat_label.dart';
import 'package:nushi/transcript/history_mark.dart';
import 'package:nushi/transcript/message_actions.dart';
import 'package:nushi/transcript/message_pins.dart';
import 'package:nushi/transcript/missed_run.dart';
import 'package:nushi/transcript/notice_row.dart';
import 'package:nushi/transcript/offers.dart';
import 'package:nushi/transcript/plan_view.dart';
import 'package:nushi/transcript/questions/question_card.dart';
import 'package:nushi/transcript/retried_mark.dart';
import 'package:nushi/transcript/scheduled_label.dart';
import 'package:nushi/transcript/step_menu.dart';
import 'package:nushi/transcript/stop_label.dart';
import 'package:nushi/transcript/thinking.dart';
import 'package:nushi/transcript/todo_items.dart';
import 'package:nushi/transcript/tool_calls.dart';
import 'package:nushi/transcript/transcript_entries.dart';
import 'package:nushi/transcript/turn_retry.dart';

/// The widest a user message's bubble goes (ADR 0076).
const _bubbleWidth = 640.0;

/// How much of the phone's narrow column it takes at most: the rest, empty
/// at its left, tells it from the agent's words.
const _phoneBubbleShare = 0.9;

/// One item of a transcript, by its kind.
class ItemView extends StatelessWidget {
  const new(
    this.item,
    this.chat,
    this.daemon, {
    required this.live,
    required this.still,
    super.key,
    this.onRewind,
    this.onFork,
    this.steps,
    this.asks,
    this.pinned = false,
    this.onPin,
    this.moveHere = false,
  });

  final Item item;
  final ChatState chat;
  final Daemon daemon;

  /// The newest item while the agent works.
  final bool live;

  /// The agent waits on the user (a tool call isn't running then).
  final bool still;

  /// Rewinds the chat to just before this user message, to just after this
  /// step of the agent's, or undoes this rewind, if it can be.
  final VoidCallback? onRewind;

  /// Forks a new chat up to this agent message, if it can be.
  final VoidCallback? onFork;

  /// What a tool call's context menu offers on its step.
  final StepActions? steps;

  /// The call a question stands for, whose step [steps] are of.
  final Item? asks;

  /// The message is pinned (ADR 0085): its pin action shows held down.
  final bool pinned;

  /// Pins or unpins it, if it can be: one of the agent's messages.
  final VoidCallback? onPin;

  /// It's the chat's [moveOffer], on the Mac: its row offers Move chat
  /// here, and only then keeps the button's room (ADR 0150).
  final bool moveHere;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    // What the transcript leaves out (transcriptEntries), wherever an item
    // is drawn on its own.
    if (!shownItem(item, assistant: daemon.isAssistantChat(chat.id))) {
      return const SizedBox.shrink();
    }
    switch (item.kind) {
      // A schedule's message, on the Mac and the phone (ADR 0168).
      case ItemKind.ITEM_KIND_USER_MESSAGE when item.scheduled.isNotEmpty:
        return ScheduledLabel(item);
      // The end of a turn another chat was told of (ADR 0170).
      case ItemKind.ITEM_KIND_USER_MESSAGE when isChatEnded(item):
        return ChatEndedLabel(item, daemon);
      case ItemKind.ITEM_KIND_USER_MESSAGE:
        return TouchTargets.of(context)
            ? _phoneBubble(context)
            : _bubble(context);
      case ItemKind.ITEM_KIND_TOOL_CALL:
        if (item.hasFindings()) return FindingsCard(item.findings, chat);
        if (isWorkflow(item)) {
          return WorkflowCard(item, chat, daemon: daemon, still: still);
        }
        return ToolCallView(
          item,
          still: still,
          refs: _refs,
          offer: moveHere ? MoveHereButton(item, chat, daemon) : null,
          links: ChatToolLinks(daemon, chatId: chat.id, home: chat.home),
          steps: steps,
        );
      case ItemKind.ITEM_KIND_QUESTION:
        final card = QuestionCard(
          item,
          agent: chat.agentName,
          // The chat keeps what's written in one that waits; a settled
          // one (answered, cancelled, ended with its turn) shows no draft,
          // and what was kept for it goes here, where it would be made.
          draft: item.status == 'pending'
              ? chat.answers.putIfAbsent(item.id, QuestionDraft.new)
              : chat.answers.remove(item.id) ?? QuestionDraft(),
          onAnswer: (answer) async {
            await daemon.client.answerQuestion(
              AnswerQuestionRequest(
                chatId: chat.id,
                itemId: item.id,
                decline: answer == null,
                answers: answer,
              ),
            );
            chat.answers.remove(item.id); // sent: nothing to keep
          },
        );
        return switch (asks) {
          final call? => StepMenu(call, steps, child: card),
          null => card,
        };
      case ItemKind.ITEM_KIND_THOUGHT:
        return ThoughtView(item, live: live);
      case ItemKind.ITEM_KIND_PLAN:
        return PlanView(item, chat, pinnable: true);
      // The agent added, changed or removed a schedule in that turn
      // (ADR 0168): a chip, as small as what it says.
      case ItemKind.ITEM_KIND_NOTICE when item.status == 'schedule':
        return Align(
          alignment: Alignment.centerLeft,
          child: NotePill(item.text, icon: Icons.schedule, tip: item.text),
        );
      // The agent sent its model request again: a small grey chip, not
      // its words.
      case ItemKind.ITEM_KIND_NOTICE when item.status == 'retried':
        return RetriedMark(
          item.text,
          again: RetriedMark.againOf(item),
          why: item.retriedWhy,
        );
      // A schedule's run that was missed, offered (ADR 0168): its chip
      // and Run now.
      case ItemKind.ITEM_KIND_NOTICE when item.status == 'missed_run':
        return MissedRunOffer(item, chat, daemon);
      // What a focus chat did with its To do item, with Open.
      case ItemKind.ITEM_KIND_NOTICE when isTodoNotice(item):
        return TodoNotice(item, chat, daemon);
      case ItemKind.ITEM_KIND_NOTICE
          when const {
            'compacted',
            'summary',
            'history_differs',
          }.contains(item.status):
        return HistoryMark(item, agent: chat.agentName);
      // The agent's model writes the summary that this line then becomes.
      case ItemKind.ITEM_KIND_NOTICE when item.status == 'compacting':
        return Center(child: BusyWords('${item.text}…'));
      // Its agent isn't signed in: the ways it signs itself in, a failed
      // reopen's options (ADR 0145). The phone keeps the plain notice, with
      // Try again: the login opens the Mac's browser.
      case ItemKind.ITEM_KIND_NOTICE
          when item.status == 'reopen_failed' &&
              item.options.isNotEmpty &&
              !daemon.remote:
        return SignInCard(item, chat, daemon);
      case ItemKind.ITEM_KIND_NOTICE:
        final (icon, color) = switch (item.status) {
          'cancelled' => (Icons.stop_circle_outlined, t.textMuted),
          'taken_back' || 'rewound' => (Icons.undo, t.textMuted),
          // The agent working on its own: a chapter without a message.
          'own_turn' => (Icons.update, t.textMuted),
          // Nushi named the worktree's branch after the chat, or the
          // folder was switched to another branch.
          'branch_renamed' ||
          'branch_switched' => (Icons.account_tree_outlined, t.textMuted),
          'error' ||
          'turn_failed' ||
          'not_ready' ||
          'folder_gone' ||
          'reopen_failed' => (Icons.error_outline, t.crashed),
          // Its agent deleted the session: nothing broke.
          'session_gone' => (Icons.history_toggle_off, t.textMuted),
          // The agent's own notice, not its model's words (Claude Code's),
          // or what a command Nushi ran in its place did (Claude's /plan).
          'agent_notice' || 'command' => (Icons.info_outline, t.textMuted),
          'agent_warning' => (Icons.warning_amber_rounded, t.needs),
          _ => (Icons.info_outline, t.needs),
        };
        // A reopen or a turn that failed: what helps.
        final again = failedTurnRetry(chat, item);
        final fix = switch (item.status) {
          // The phone has neither page.
          'not_ready' when !daemon.remote => (
            '${setUpIn(chat.agent).title}…',
            () => daemon.openSettings(
              section: setUpIn(chat.agent),
              agent: chat.agent,
            ),
          ),
          'folder_gone' => (
            'Move…',
            () => moveChat(context, daemon, chat, gone: true),
          ),
          'reopen_failed' => ('Try again', () => daemon.reopen(chat)),
          // Continue when the turn got somewhere, else Try again.
          'turn_failed' when again != null => (
            again.label,
            () async {
              final r = again.request;
              if (r == null) return await daemon.continueTurn(chat.id);
              // Its images, if they came as references, go whole.
              final images = await daemon.images.whole(chat.id, r.images);
              await daemon.sendPrompt(
                r.deepCopy()
                  ..images.clear()
                  ..images.addAll(images),
              );
            },
          ),
          'rewound' when onRewind != null => ('Undo', onRewind),
          // A session gone: the bar in the composer's place has Delete….
          _ => null,
        };
        return NoticeRow(icon, color, item.text, [
          // Back in the middle of a turn: on from there, with no message.
          if (onRewind != null && item.unfinished && goesOn(chat))
            Button(
              label: 'Continue',
              onPressed: () => daemon.continueTurn(chat.id),
            ),
          // The chat may be too long for the model: a way that asks none.
          if (again != null && item.tooLong)
            Button(
              label: 'Compact without the model',
              tooltip:
                  'Cuts the chat down to a list of your messages. '
                  'Nothing is sent.',
              onPressed: chat.busy
                  ? null
                  : () => daemon.compactWithoutModel(chat.id),
            ),
          // It failed over a key or an address (API 187), which the phone
          // can't change.
          for (final o in item.options)
            if (o.kind == 'link') PageButton(o),
          if (item.options.any((o) => o.id == 'connections') && !daemon.remote)
            Button(
              label: 'Model providers…',
              onPressed: () => daemon.openSettings(section: .connections),
            ),
          if (fix case (final label, final onPressed))
            Button(label: label, onPressed: chat.busy ? null : onPressed),
        ]);
      case ItemKind.ITEM_KIND_AGENT_MESSAGE
          when item.status == 'stopped_by_safeguards':
        return StoppedView(item);
      case ItemKind.ITEM_KIND_PERMISSION:
        return PermissionCard(
          item,
          links: ChatToolLinks(daemon, chatId: chat.id, home: chat.home),
          onAnswer: (option) => daemon.client.answerPermission(
            AnswerPermissionRequest(
              chatId: chat.id,
              itemId: item.id,
              optionId: option,
            ),
          ),
        );
      // The agent's messages, and kinds a newer daemon sends: ItemKind is
      // a protobuf enum, so a switch on it can't be exhaustive.
      // ignore: no_default_cases
      default:
        // The assistant's offers (ADR 0168) leave its text for their
        // buttons under it, in its side chat too, a fork of its session;
        // in any other chat they're text.
        final offering =
            daemon.isAssistantChat(chat.id) || daemon.isAssistantSide(chat.id);
        final (:text, :offers) = offering
            ? splitOffers(item.text, live: live)
            : (text: item.text, offers: const <String>[]);
        // A review's findings written as JSON (Claude's /code-review run
        // in a terminal, without ReportFindings: ADR 0035) show as their
        // card.
        final found = findingsInText(text);
        final said = Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          spacing: 4,
          children: [
            if (found == null)
              LinkedMarkdown(text, chat, daemon, live: live)
            else ...[
              if (found.before.isNotEmpty)
                LinkedMarkdown(found.before, chat, daemon, live: false),
              Padding(
                padding: const EdgeInsets.symmetric(vertical: 4),
                child: FindingsCard(
                  found.findings,
                  chat,
                  json: found.json,
                  key: const ValueKey('findings'),
                ),
              ),
              if (found.after.isNotEmpty)
                LinkedMarkdown(found.after, chat, daemon, live: live),
            ],
            if (item.images.isNotEmpty)
              Thumbnails(item.images, size: 240, refs: _refs),
          ],
        );
        // The offers keep their own room: once a message is sent after
        // the reply they go, and it's laid out as one without them.
        final message = offers.isEmpty
            ? said
            : Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  said,
                  OfferRow(
                    offers: offers,
                    item: item,
                    chat: chat,
                    daemon: daemon,
                  ),
                ],
              );
        if (TouchTargets.of(context)) return message;
        return MessageActions(
          actions: () => [
            // As Claude's: Copy, Fork, then the pin.
            CopyAction(text),
            if (onFork case final fork?)
              IconTap(
                Icons.call_split,
                size: 15,
                color: t.textMuted,
                tooltip: 'Fork from here: a new chat up to this message',
                onTap: fork,
              ),
            if (onRewind case final rewind?)
              IconTap(
                Icons.history,
                size: 15,
                color: t.textMuted,
                tooltip: 'Rewind to here: $rewindStepTip',
                onTap: rewind,
              ),
            if (onPin case final pin?) PinAction(pinned: pinned, onTap: pin),
            if (item.sent != 0) MessageTime(item.sent.toInt()),
          ],
          child: message,
        );
    }
  }

  /// Where the item's images that came as references come from.
  ImageRefs get _refs => (images: daemon.images, chatId: chat.id);

  /// Whether something of the agent's follows this message: it read it.
  bool get _answered => chat.items
      .skip(chat.items.indexOf(item) + 1)
      .any(
        (i) => i.kind != ItemKind.ITEM_KIND_USER_MESSAGE && i.parent.isEmpty,
      );

  /// A user message on the Mac: a bubble at the column's right, its actions
  /// under it on hover.
  Widget _bubble(BuildContext context) {
    final t = NushiTheme.of(context).t;
    return MessageActions(
      end: true,
      actions: () => [
        ReadMark(read: _answered, agent: chat.agentName),
        if (item.sent != 0) MessageTime(item.sent.toInt()),
        CopyAction(item.text),
        if (onRewind case final rewind?)
          IconTap(
            Icons.history,
            size: 15,
            color: t.textMuted,
            tooltip: withKey('Rewind to here', rewindKeyText ?? ''),
            onTap: rewind,
          ),
      ],
      child: RewindTarget(
        onRewind: onRewind,
        child: ConstrainedBox(
          constraints: const BoxConstraints(maxWidth: _bubbleWidth),
          child: Container(
            padding: const EdgeInsets.symmetric(horizontal: 18, vertical: 12),
            decoration: BoxDecoration(
              color: t.userBand,
              borderRadius: BorderRadius.circular(NushiTheme.panel),
            ),
            child: _contents(context),
          ),
        ),
      ),
    );
  }

  /// A user message on the phone: the same bubble at the right, one corner
  /// pointing to who sent it, wider beside the narrow column. Its actions
  /// need a pointer, so it has none here.
  Widget _phoneBubble(BuildContext context) {
    const round = Radius.circular(NushiTheme.panel);
    return LayoutBuilder(
      builder: (context, box) => Align(
        alignment: Alignment.centerRight,
        child: RewindTarget(
          onRewind: onRewind,
          child: Container(
            constraints: BoxConstraints(
              maxWidth: min(box.maxWidth * _phoneBubbleShare, _bubbleWidth),
            ),
            padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 10),
            decoration: BoxDecoration(
              color: NushiTheme.of(context).t.userBand,
              borderRadius: const BorderRadius.only(
                topLeft: round,
                topRight: round,
                bottomLeft: round,
                bottomRight: Radius.circular(NushiTheme.tag),
              ),
            ),
            child: _contents(context),
          ),
        ),
      ),
    );
  }

  /// A user message's contents, in its bubble; one another
  /// chat's agent sent is headed by that chat's pill (ADR 0170).
  Widget _contents(BuildContext context) => Column(
    crossAxisAlignment: CrossAxisAlignment.start,
    spacing: 6,
    children: [
      if (isFromChat(item)) ...[
        FromChatPill(item.fromChat, daemon),
        const SizedBox(height: 2),
      ],
      if (item.toSubagentName.isNotEmpty) _ToSubagentMark(item, chat),
      if (item.images.isNotEmpty) Thumbnails(item.images, refs: _refs),
      ?messageFiles(context, item, chat),
      if (item.text.isNotEmpty) UserMessageText(item.text),
    ],
  );
}

/// Which subagent a message was for (the agent was asked to pass it on, or
/// to stop it or a background command), and how that went: the bubble's
/// marker, in the chat's transcript and in the subagent's pane, where it
/// shows among the subagent's steps. A click opens the subagent's pane.
class _ToSubagentMark extends StatelessWidget {
  const new(this.item, this.chat);

  final Item item;
  final ChatState chat;

  @override
  Widget build(BuildContext context) {
    final theme = NushiTheme.of(context);
    final t = theme.t;
    final agent = chat.agentName;
    final stop = item.toSubagentStop;
    final (state, color) = switch (item.toSubagentState) {
      'sending' when stop => ('waiting for $agent to stop it', t.userBandMuted),
      'relayed' when stop => ('stopped', t.userBandMuted),
      'failed' when stop => ('$agent didn’t stop it', t.crashed),
      'sending' => ('waiting for $agent to pass it on', t.userBandMuted),
      'relayed' => ('passed on', t.userBandMuted),
      'failed' => ('$agent didn’t pass it on', t.crashed),
      _ => ('', t.userBandMuted),
    };
    // A stop is one line, as it was queued (stopLabel); the command it
    // stops can be many.
    final label = stop
        ? Text.rich(
            TextSpan(
              children: [
                stopLabel(
                  theme,
                  t.userBandMuted,
                  chat,
                  name: item.toSubagentName,
                  call: item.toSubagent,
                ),
                // A gap, not a comma: after a command's code ink a comma
                // reads as part of the command.
                if (state.isNotEmpty) ...[
                  const WidgetSpan(child: SizedBox(width: 8)),
                  TextSpan(text: state, style: theme.ui(color, size: 12)),
                ],
              ],
            ),
            maxLines: 1,
            overflow: TextOverflow.ellipsis,
          )
        : Text.rich(
            TextSpan(
              children: [
                TextSpan(
                  text: '→ ${item.toSubagentName}',
                  style: theme.ui(
                    t.userBandMuted,
                    size: 12,
                    weight: FontWeight.w600,
                  ),
                ),
                TextSpan(
                  text: ', through $agent${state.isEmpty ? '' : ', $state'}',
                  style: theme.ui(color, size: 12),
                ),
              ],
            ),
          );
    if (item.toSubagent.isEmpty) return label;
    return Align(
      alignment: Alignment.centerLeft,
      child: Tap(
        onTap: () => chat.openPane(item.toSubagent),
        tooltip: 'Open ${stopCommand(item.toSubagentName)}’s steps',
        child: label,
      ),
    );
  }
}

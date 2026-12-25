# Glossary

Use these terms in the UI, code and docs. Add new user-facing terms here first. The last two columns give code names and architectural decision records (ADRs).

## Chats and agents

| Term | Meaning | Code | ADR |
|---|---|---|---|
| **Agent** | A coding program that runs a chat. Claude, Codex, Ante, Pi, PiG, oh-my-pi, OpenCode, Freehand and Antigravity use your CLI, login, settings and history. Nushi includes Deshi (ADR 0173). | `features/agents`, proto `Agent` | 0037 |
| **Model provider** | A server and key for Deshi. The server can be Anthropic or a gateway that supports its Messages API. Other agents manage their own providers. | `connections/`, proto `Connection`, `deshi.Host` | 0173 |
| **Harness** | The program that controls permissions and keeps session history. The UI calls it an agent. | `chats.Harness`, `claude.Harness`… | 0007, 0008, 0077 |
| **Adapter** | A former npm program for ACP. Go agents replaced the Claude adapter on 2026-11-04 and codex-acp on 2026-12-07. | proto `Agent.adapter` (reserved) | 0037, 0066, 0142 |
| **Bridge** | Nushi’s translator for an agent without native ACP support. Examples include `nushid ante-acp`, `nushid pi-acp` and `nushid pig-acp`. | `internal/ante`, `internal/pi` | 0030, 0039, 0078 |
| **Go agent** | Nushi’s ACP implementation for your `claude` or `codex` CLI. It requires no Node installation or separate setup. | `claudeacp`, `nushid claude-acp`; `codexacp`, `nushid codex-acp` | 0066, 0142 |
| **ACP** | Agent Client Protocol. The daemon uses it to communicate with agents. | `github.com/afrase/acp-go` | 0041 |
| **Chat** | An agent session with the title, folder, worktree and picks that Nushi keeps for it. | `model.ChatRecord` (the record), `model.Chat` (a snapshot), proto `Chat` | 0008 |
| **Session** | The conversation the agent saves and resumes. A chat uses one session at a time. A move or rewind can start another. | `SessionID`, `AgentSession`, ACP `session/*` | 0008 |
| **Session started elsewhere** | A session you start in a terminal and open from **New chat › Sessions**. | `ListAgentSessions`, `OpenAgentSession`, `FoundSession` | 0035 |
| **Turn** | One message and the work the agent does in response. Stop ends the turn. | `ChatStatus.busy`, `CancelTurn` | 0044 |
| **Turn's end** | The daemon reports how a turn ended. The agent finished (done). An error or unexpected exit interrupted it (failed). You or Nushi stopped it (stopped). Notifications, pushes and receipts use this result. | `model.TurnEnd`, `ChatStatus.ended`, `ChatState.ended` | 0054 |
| **Message** | Text, file mentions, attachments or images you send. | `model.Message`, `SendPrompt`, `UserMessage` | |
| **Prompt** | ACP’s term for a message. In the UI, reserve prompt for "permission prompt". | `SendPrompt` | |
| **Item** | A transcript entry in code. In prose, use entry or name the kind of entry. | `model.Item`, `ItemKind` | 0026 |
| **Tool call** | One tool invocation. Its **tool row** shows progress, duration and output. | `ToolCall` item, `ToolCallView`, `Item.started`/`ended`, `CallTime` | |
| **Run** | Consecutive tool rows under one summary, such as "Read 4 files, running make test". Duration spans the first call’s start to the last call’s end. | `RunView`, `RunLine`, `runTime` | |
| **Thought** | The agent's thinking: "Thinking…", then "Thought for 12s". | `Thought`, `ThoughtLine` | |
| **Plan** | The agent’s checklist. Nushi pins the latest unfinished plan above the composer. | `Plan`, `PlanEntry`, `plan_view.dart`, `PinnedPlan`, pref `planCollapsed` | 0135 |
| **Notice** | A transcript entry about a turn or session event, such as "Stopped by safeguards" or "Compacted here". | `Notice`, `AgentNotice` | |
| **Permission prompt** | A request from the agent to use a tool. Only you can answer it. | `Permission` item, `PermissionCard`, `AnswerPermission` | 0007 |
| **Question** | A form the agent asks you to complete, such as Claude’s AskUserQuestion or Deshi’s `ask`. The pick bar shows your selection. An option can include a **preview** (`Option.preview`). | `Question` item, `Field`, `QuestionCard`, `PickBar`, `AnswerQuestion` | 0009 |
| **Needs you** | A pending permission prompt, question or failed pull request check that triggers Ask to fix. "Needs you ↓" applies only to prompts and questions. | `waiting` (`ChatStatus`, `ChatPhase`), `needsYou`, `WaitingCard` | 0138 |
| **Chat states** | Status labels include needs you, working, in background, done, asleep, idle, new, expired, couldn't start and archived. A running workflow or autonomous work also counts as working. | `ChatPhase`, `phaseWord` | |
| **Done** | A turn finished or failed while the chat was out of view. Opening the chat clears the mark. | `ChatRecord.Done`, proto `Chat.done`, `ChatState.done`, `ChatPhase.done` | |
| **Subagent** | A helper the agent starts for a task. Its work time excludes waits. Some agents support stopping a single helper. Ante stops helpers only with the turn. | `Subagent` (`worked`, `working_since`, `tokens`), `Item.Agent`, `SubagentPane` | 0044 |
| **Message to a subagent** | A message the agent passes to its running helper ("To Explore, through Claude"). | `model.ToSubagent`, `Item.ToSubagentName`, `claude/subagents.go`, `to_subagent.go`, proto `to_subagent`, `to_subagent_name`, `Draft.toSubagent` | |
| **Background task** | A subagent, command or workflow that continues after its turn ends. The Background tasks widget also lists completed tasks. | `ChatStatus.background`, `StopTask` | 0044, 0127 |
| **Workflow** | A Claude script that runs subagents in phases. A running workflow counts as work. After an hour without changes, Nushi marks it stalled and stops counting it as work. It may still be running. | `model.Workflow`, proto `Workflow`, `Item.Workflow`, `ChatStatus.workflows`, `workflows.go`, `WorkflowCard` | 0127 |
| **Workflow pane** | A view of a workflow’s phases, agents and steps. | `WorkflowPane`, `GetWorkflow`, `GetWorkflowAgent` | 0127 |
| **Phase** | A workflow stage. "Review 5/7" means five of seven agents finished. A planned phase the workflow skips becomes "not reached" when the run ends. | `WorkflowPhase`, `Workflow.planned` | 0127, 0141 |
| **Background command** | A command the agent leaves running. Claude’s Monitor watch also counts, even though it shows no output. | `BackgroundCommand` (Go and proto), `background_commands.dart`, `BackgroundCommandPane`, `Item.TaskID`, `background.go` | |
| **Queue** | Messages that wait for the agent. If it accepts steering, a message joins the current turn. Otherwise it starts the next turn. While Deshi waits for an answer, the button reads **Send instead** and the message takes the question back. | `QueuedMessage`, `ChatQueue`, `SendPrompt.queue`, `Unqueue`, `QueuePills` | |
| **Message from a chat** | A separate turn from another agent via `chat_send` or `chat_new`. The **From** label names the sending chat. A requested completion notice starts a turn in the sender and adds an **ended label**. **Started by** identifies the chat that created another chat. | `Item.FromChat`, `Chat.StartedBy`, `chats.PromptFrom`, `features/otherchats` | 0170 |
| **Stop and send** | Stop the current turn and start another with your message. Queue can steer a running turn instead. | `SendPrompt.now` | |
| **Side chat** | A fork beside the original chat. Closing it archives it if it contains messages. **Keep as chat** moves the fork to the sidebar. Hiding it leaves it open. | `ForkChat`, `CloseSideChat`, `KeepSideChat`, `ArchiveSideChat`, `RestoreSideChat`, `sides.go`, `side_archive.go`, `side_chat.dart`, `Daemon.openSide` | 0067, 0115 |
| **Fork** | A separate chat with the same agent, folder, worktree and picks. It copies the whole conversation or everything through a selected reply. Its title includes "(fork)". | `ForkAsChat`, `Item.forkable`, `forks.go`, `fork_chat.dart` | 0067 |
| **Pinned message** | An agent reply you bookmark in the transcript. The daemon keeps the title and pin for desktop and phone. | `Chat.pinned_messages`, `Chat.message_pins`, `ChatRecord.Pins`, `MessagePin`, `PinMessage`, `message_pins.dart` | 0085 |
| **Pins rail** | Transcript navigation for **Session start** and pinned messages. The longest dash marks the current position. | `Rail` (`rail.dart`, `rail_dashes.dart`, `rail_menu.dart`), `message_pins.dart` | 0085 |
| **Rewind** | Return to the point before your message and restore it to the composer. Files stay unchanged. Most agents fork the session. Deshi rewinds in place, supports individual agent steps and offers **Undo**. | `RewindChat`, `Item.ForkAt`, `Rewindable` | 0020 |
| **Sleep** | Stop the agent but keep the chat. Automatic sleep defaults to 30 idle minutes. A message or **Wake** resumes the session. | `SleepChat`, `ChatStatus.asleep` | 0032 |
| **Wake** | Resume a sleeping session without sending a message. | `WakeChat` | 0032 |
| **Archive** | Stop the agent and keep the chat read-only at the end of the list. **Unarchive** reopens it. | `ArchiveChat`, `ChatRecord.Archived` | |
| **Reload** | Restart the agent in its session to apply changes to MCP servers. | `ReloadChat` | |
| **Move** | Continue the chat in another folder or worktree. The agent forks its session there. | `MoveChat`, `moveChat`, `MoveHereButton`, `moveOffer`, `MoveChatHere` | 0014, 0150 |
| **Delete** | Delete the chat and the agent’s history. Deleting its worktree and branch requires your choice. | `PlanDeleteChat`, `DeleteChat` | 0015 |
| **Expired** | A chat whose agent deleted its session. Any saved transcript remains read-only. **Start a new chat here** uses the same folder. | `session_gone`, `RemovedChat` | 0015, 0047 |
| **Transcript** | The conversation as Nushi shows it, including messages, tool calls, subagents and plans. | `transcript.dart`, `items.dart` | 0026 |
| **Earlier messages** | Entries before the **recent part** that loads first. Scrolling up loads earlier pages. | `ChatState.older`, `Daemon.loadOlder`, `EarlierMessages`, `GetChatRequest.recent`, `GetChatItems` | 0026 |
| **Vim mode** | [Transcript navigation and selection](chats.md#vim-mode-in-the-transcript) with Normal, Visual and Visual line modes. By default, Esc enters Normal mode and ⌃C stops a turn. | `vimKeys`, `vimBindings` (`vim.bindings` in settings.json), `TranscriptVim`, `vim_chat_keys.dart`, `vim_bindings.dart` | 0157 |
| **Markdown**, **As shown** (a copy) | Markdown preserves source markup. As shown copies visible text, including `•` and tabs between cells. **Copy selected text as** controls ⌘C and Vim’s `y`. ⇧⌘C uses the other form. Reply and Side chat always quote Markdown. | `CopyForm`, pref `copySelectionAs`, `selectionText`, `selectedMarkdown`, `CopySelectionArea` | 0161 |
| **Nushi's copy** | A read-only transcript that preserves messages the agent no longer replays. See [History](chats.md#history). | `internal/transcripts`, `TranscriptCopy` | 0047 |
| **Mode** | The agent’s permission mode, such as Auto or Plan. This is the only permission control. | `ConfigOption` category `mode`, `ChatRecord.Mode` | 0007 |
| **Model**, **Effort** | Model selects what the agent runs. Effort controls how much reasoning it uses. | `ConfigOption` categories `model`, `thought_level` | 0060 |
| **Picks** | Options Nushi restores when a session opens. New chats start with the last picks for that agent. | `ChatRecord.Picks` | 0060 |
| **Queued change** | An option the daemon applies when the agent is ready, before the next queued message. **Queued** requires no action. | `ConfigOption.pending`, `chat.pending` | 0060 |
| **Ultracode** | Claude Code’s standing multi-agent workflows for a chat. Off by default. | `ChatRecord.Ultracode`, `ultracodeID` | |
| **Fast** | Claude’s fast mode in the agent options menu. | `ConfigOption` id `fast` | |
| **Slash command** | A `/` command, usually from the agent. The app handles `/copy`. The daemon handles Claude’s `/plan` outside the terminal. | `Command`, `ChatCommands`, `TerminalCommands`, `OptionCommand`, `SendPromptResponse.ran_command` | 0075, 0088 |
| **Context** | What occupies the agent’s context window. The Context widget shows the breakdown. | `GetContextUsage`, `ContextUsage` | 0017 |
| **Auto-compact at** | Claude’s per-model threshold for summarizing a conversation. The Context widget sends `/autocompact` with Auto, 1M, 500k, 400k or 300k. | `AutoCompact`, `AutoCompactRow`, `auto_compact.dart` | 0092 |
| **Findings** | The transcript card with results from `/code-review`. | `Findings`, `Finding`, `FindingsCard` | |
| **Trust card** | A list of hooks, MCP servers or extensions a folder can run. **Start anyway** starts the agent there. | `features/trust`, `CheckFolder`, `TrustFolder`, `FolderRun`, `TrustCard` | 0023, 0029, 0031 |
| **Branch note** | A tag before your next message after a branch rename or switch, such as `<nushi-branch-renamed from="…" to="…"/>`. The transcript adds ", told the agent". | `branchNote`, `branch_switched` | 0016 |
| **Nushi's tools** | Nushi’s MCP server provides Jira tools, `show` for files and local pages, and `preview_list`, `preview_start`, `preview_stop` and `preview_logs` for dev servers. The beta tools `chats_list`, `chat_read`, `chat_send` and `chat_new` work across chats. `chats_activity` requires the assistant. `chat_rename` changes a title. | `internal/tools`, `features/preview`, `servers.AgentTools`, `features/otherchats`, `nushid tools-mcp` | 0043, 0068, 0100, 0158, 0170 |

## The app's parts

| Term | Meaning | Code | ADR |
|---|---|---|---|
| **Daemon** | The background helper `nushid` runs agents, terminals and checks. It continues after the app quits. | `cmd/nushid`, `Nushi Daemon.app` | 0002, 0036 |
| **Restart daemon** | Restart the helper. An older version restarts automatically when idle. | `RestartWhenIdle`, `features/restart` | 0056 |
| **Sidebar** | The left column for projects, chats, integrations and settings. **Arrange** controls grouping. ⌘\ toggles the sidebar. | `sidebar.dart`, `sidebar_chats.dart`, `sidebar_links.dart`, `sidebar_row.dart`, `sidebar_groups.dart`, `sidebar_group_header.dart`, `sidebar_grouped.dart`, `sidebar_rows.dart`, `slide_list.dart`, `list_motion.dart`, `sidebar_button.dart`, `sidebarHidden` | 0080 |
| **Project** | A folder and its chats, including all worktrees of a repository. Empty projects stay until you remove them. This also defines the project scope for MCP servers and skills. | `sidebarGroups`, `sidebarProjects`, `sidebarChats` | 0112 |
| **Project rail** | An optional column of tiles that filters chats by project. It requires project grouping and a sidebar at least 250 wide on Mac. Dragging a tile also reorders the project. | `ProjectRail`, `project_rail.dart`, `projectRail` (`projectRailOn`), `sidebarProject`, `shownProject` | 0112 |
| **Tile** | A project’s square icon. A custom image, emoji or two characters override the repository icon or folder initials. Framing and trimming preserve the original file. Tiles measure 20 in the sidebar and 38 in the project rail. | `ProjectTile`, `FolderTile`, `TileLook`, `TileCrop` (a framing), `TileFramer`, `TileTrim` (a trim), `TileTrimmer`, `TileFrames`, `TilePictureView`, `TileMark`, `projectTiles`, `project_tile.dart`, `tile_look.dart`, `tile_images.dart`, `tile_picture.dart`, `tile_crop.dart`, `tile_framer.dart`, `tile_trim.dart`, `tile_trimmer.dart`, `tile_frames.dart`, `tile_mark.dart`, `GetProjectIcon`, `internal/projecticon` | 0112 |
| **Title buttons** | The fixed sidebar, Back and Forward buttons beside the window controls. | `TitleButtons`, `SidebarButton`, `sidebar_button.dart` | 0118 |
| **Back and Forward** | Navigation through chats, Jira and GitHub. It skips archived and deleted chats. Browser tabs keep separate histories. | `Visits`, `Visit`, `visits.dart`, `Daemon.goBack`, `goForward`, `Act.back`, `Act.forward` | 0119 |
| **Type to write** | Typing goes to the composer when no other text field has focus. | `typeIntoBox`, `type_to_box.dart`, `Draft.typed`, `openMenus` | 0121 |
| **Peek** | A temporary sidebar over the chat. Hover over the sidebar button or left edge to see it. Click the button to keep it open. | `SidebarBeside`, `sidebar_beside.dart`, `Sidebar.floating` | 0118 |
| **Arrange menu** | The sidebar menu for grouping, sorting, visibility, sections and projects. | `ArrangeButton`, `sidebar_arrange.dart`, `arrangement.dart`, `arrangeSidebar` | 0089 |
| **Project's sort** | A project’s sort order overrides the sidebar default. Choices include Manual, Last updated, Date created and Name. | `ProjectSort`, `projectSorts` (`sidebar.projectSorts` in the settings file), `projectSort`, `ProjectSortButton`, `project_sort.dart` | 0120 |
| **Section** | A custom group of chats below Pinned. The Mac stores its name and order locally. | `Section`, `sidebarSections`, `sidebar_sections.dart` | 0089 |
| **Pinned** | Chats above the project lists. Pinning a chat removes it from its project list. The daemon shares the order with the phone. | `Chat.pin`, `ChatRecord.Pin`, `PinChats`, `PinnedSection`, `chat_pins.dart` | 0064 |
| **Chat color** | An optional label shared with the phone. The daemon stores a name (blue, teal, violet, amber, rust, magenta, slate or green). The theme supplies the color. | `Chat.color`, `ChatRecord.Color`, `SetChatColor`, `ChatColor`, `ColorChip`, `Tokens.avatars`, `chat_colors.dart` | |
| **Theme** | A palette with light and dark sets. Desktop themes come with Nushi or from `themes` in the data folder. The phone always uses Nushi’s palette. | `ColorTheme`, `builtInThemes`, `colorTheme`, `ThemeFiles`, `theme_file.dart` | 0086 |
| **App font**, **Code font** | Desktop fonts for UI text and code. IBM Plex Sans and JetBrains Mono serve as defaults, fallbacks and phone fonts. The terminal has a separate setting. | `appFont`, `codeFont`, `NushiTheme.uiPicked`, `codePicked`, `FontsGroup`, `Fonts` | 0114 |
| **Folder** | Where a chat's agent works. A chat with No folder gets a scratch folder of its own. | `ChatRecord.Folder`, `ChatRecord.Scratch` | |
| **Worktree** | A Git checkout for a chat. New worktrees use `.worktrees/<two words>` and branch `nushi/<two words>`. [Removal](chats.md#worktrees) can lose changed, untracked or ignored files and commits without a branch. You must select each risky action explicitly. | `Worktree`, `GitWorktree`, `WorktreeLoss.needsForce` | 0016, 0063 |
| **Related worktree** | A separate checkout a subagent or workflow uses. Nushi tracks its last commit and shows a [read-only diff](chats.md#identify-related-worktrees). Review comments go to the chat’s agent. **Merged** covers commits on the chat’s branch or base and pull requests GitHub merged, including squash merges. **Removed** means the checkout is gone. | `RelatedWorktree`, `GetRelatedWorktrees`, `GetRelatedWorktreeStats`, `related.go`, `related_worktrees.dart` | 0081 |
| **Branch** | The current Git branch in the chat’s folder. | `RenameBranch`, `SwitchBranch`, `GitBranch` | 0016 |
| **Local branch** | A branch in your clone. Git keeps it while a worktree uses it. Deleting it can lose commits missing from its base. | `deleteBranch`, `forceBranch`, `DeleteChatBranch` | 0016, 0063 |
| **Chat header** | The top row with the chat title, agent, model, tabs and controls. | `ChatHeader` | |
| **Bars** | Persistent notices below the header, such as a pending daemon restart. They move the content down. A toast floats above it. | `TopBar`, `BarsRow`, `TopBars`, `DaemonBanner`, `DaemonUpdateBar`, `NoticeBar` | 0128 |
| **Tabs** | The header control for Chat, Changes and Pull request when available. | `chat_keys.dart`, `Segmented` | 0071, 0111 |
| **Composer** | The area below the transcript for writing a message, choosing options and controlling a turn. "The box" means its text field. | `Composer`, `isSendKey`, pref `enterStartsLine` | 0147 |
| **Spell check** | The macOS spelling checker for messages, comments, reviews and replies. A dotted underline marks a typo. **Next Typo** opens suggestions. | `SpellCheck`, `SpellMenu`, `SpellField`, `Speller`, `ComposerText`, pref `checkSpelling` | 0083 |
| **Draft** | Unsent text, attachments and reply cards. Nushi saves drafts on disk, including subagent messages, GitHub and Jira comments and inline reviews. | `Draft`, `Drafts`, `drafts.json`, `commentDraft` | 0062, 0027 |
| **Reply card** | A quote attached to a message, such as a review thread or failed check. GitHub cards include the configured request and identify the quote as data. | `ReplyCards`, `QuoteBlock`, `CardAsk`, `cardAsks` | 0059 |
| **Side pane** | A column for a side chat, files, a subagent or browser tabs. It can cover the transcript in a narrow window. | `beside.dart` (`Beside`, `SidePane`), `beside_fit.dart`, `chat_panes.dart`, `panes.dart`, `SubagentPane`, `FilesPane`, `BrowserPane` | 0123 |
| **Details panel** | The fixed-width column of widgets between the transcript and side panes. It hides when the panes need space. | `details_panel.dart`, `DetailsPanel.width` | 0092, 0111, 0123 |
| **Widget** | A collapsible, movable part of the details panel. Examples include Context, Changes and Background tasks. Use **widget** even when it looks like a card. | `PanelWidget`, `panel_widgets.dart`, `collapsedWidgets`, `widgetOrder` | 0092, 0111 |
| **Card** | A box in a flow or list, such as a permission request or an inbox group. Use **widget** in the details panel. | `cards.dart`, `CardShell`, `CardList` (`card_list.dart`) | 0009 |
| **Artifact** | A file an agent creates for viewing, including files from workflows. The app keeps artifact pins per chat. Claude Code calls these files Outputs. | `artifacts_widget.dart`, `FileRows`, the phone's `ArtifactsScreen` | |
| **File viewer** | The live source or preview of an open file. It occupies the left side of the Files pane or the full phone screen. | `FileView`, `ShownFile`, `FilesBlank`, `preview.dart`, `WatchChatFile`, `internal/filewatch` | 0057, 0123 |
| **Path line** | The file path above the viewer. Click to copy it. The `</>` button switches between source and preview. | `PathLine`, `SourceButton`, `preview_path.dart` | 0106 |
| **Outline** | A rail of Markdown headings beside the preview. The long dash marks the current section. | `OutlinedMarkdown`, `markdown_outline.dart`, `Rail` | 0106 |
| **Unsaved changes** | File edits that exist only in the viewer. A dot marks the tab. **Changed on disk** signals a conflict. Message edits are drafts. | `FileEdit`, `ChatState.edits`, `EditBars`, `WriteChatFile`, `internal/filesave` | 0096 |
| **Change marks** | Source indicators for added lines (green), changed lines (blue) and deletions (red). The path line names the comparison base. The file tree uses the same base or, outside Git, marks files the chat wrote. See [Previews and artifacts](chats.md#previews-and-artifacts). | `LineBase`, `MarksFrom`, `NoMarks`, `MarksNote`, `marksWord`, `lineMarks`, `ChangeMark`, `ChangeCard`, `MarksAgainst`, `line_base.dart`, `line_changes.dart`, `change_marks.dart`, `marks_note.dart`, `marksBaseOf`, `TreeDots`, GetDiff's `path`, `base` and `names` | 0131 |
| **Blame** | The author and age of each line from `git blame`. "Not committed" marks new work. The `filesBlame` switch applies across files and launches. | `FileBlame`, `Blamed`, `BlameCell`, `blameCells`, `NoBlame`, `BlameShown`, `BlameEntry`, `EditorBlame`, `blame.dart`, `blame_gutter.dart`, `filesBlame`, GetBlame | |
| **Files pane** | The side pane with tabs, a file viewer and a file tree. Hiding it keeps the tabs. | `FilesPane`, `FilesTopRow`, `FilesBar`, `files_split.dart` | 0090, 0123 |
| **File tree** | The filterable list of files and folders on the right of the Files pane. | `FilesTree`, `FolderTree`, `WatchChatFolder`, `internal/folderlist` | 0090 |
| **File tab** | An open file in the Files pane. Tabs last until the app quits. | `ChatState.files` (`FileTabs`), `PreviewFile`, `PaneTabs` | 0070 |
| **Preview tabs** | An option that opens a file in a temporary italic tab. The next file replaces it unless you double-click, edit or pin it. On by default. | `previewTabs`, `FileTabs.provisional`, `DoubleClicks` | 0070 |
| **Browser pane** | The side pane that holds browser tabs, the browser bar and Servers menu. | `BrowserPane`, `ChatState.browser` (`BrowserTabs`) | 0094 |
| **Browser tab** | A web page inside Nushi, including local sites such as `localhost:3000`. In docs, **your browser** means the system default browser. | `BrowserTab`, `ChatState.browser` (`BrowserTabs`), `BrowserPane`, `BrowserPage`, `browser_bar.dart`, `browser_address.dart` | 0094 |
| **Local network access** | Permission for a page to reach this Mac or the local network. Nushi blocks access unless the page is local or you allow the site. | `localNetworkSites`, `browser_local.dart`, `LocalNetwork` | 0094 |
| **Allowed sites** | Sites you grant local network access in browser tabs. This permission does not let agents control pages. | `localNetworkSites`, `AllowedSites` (`allowed_sites.dart`) | 0094 |
| **Dev server** | A project server from a launch file, such as `npm run dev`. Chats in the same folder share it. **Not answering** means no response in 180 seconds. With `"nushi": {"noPort": true}`, the server runs as long as its program does. | `launchfile.Entry`, `servers.Service`, `DevServer` | 0095, 0098 |
| **Servers menu** | Controls for running and stopping dev servers. **Add server** drafts a request for the agent. | `ServersButton`, `servers_menu.dart`, `DevServers` | 0098 |
| **Logs drawer** | A read-only view of live output below a browser tab. It includes the server’s name, port and state. | `server_logs.dart` (`ServerLogsDrawer`, `ServerLog`), `WatchServerLog`, `DevServer.log_id` | 0100 |
| **Launch file** | A project’s dev server definitions in `.agents/launch.json` or `.claude/launch.json`. For duplicate names, `.agents` wins. | `internal/launchfile` | 0095 |
| **Changes** | The chat tab for reviewing diffs, staging files or blocks, committing and pushing the chat’s branch. | `changes_view.dart`, `GetDiff`, `FileChange`, `BlockStageButtons`, `StageHunks`, `PushButton`, `PushBranch` | 0012, 0019, 0079 |
| **Side by side, unified** | Side by side puts the old version on the left. Unified puts deletions above insertions. Narrow diffs and added or deleted files always use unified. | `diffUnified`, `DiffBox`, diff_view's `SideBySideDiff` and `UnifiedDiff` | 0107 |
| **Commit box** | The area under Uncommitted for staged changes, the commit message and Commit. | `CommitBox`, `StageCheck`, `StageFiles`, `CommitStaged` | 0079 |
| **Terminal** | A shell the daemon runs in a tab below a chat (⌃\`). | `Terminal`, `features/terminals`, `terminal_panel.dart` | 0022 |
| **Run** (a code block's) | Run a shell block in the chat’s terminal. Its latest output and exit code appear below the block. | `CodeRuns`, `CodeRun`, `RunnableBlock`, `ShellMarks` | 0084 |
| **File card** | An attachment in the composer. Desktop sends a file link. The phone sends the whole file. A sent message shows a **file chip**. | `AttachedFile`, `FileCard`, `FileChip`, `Draft.files`, `SendPromptRequest.uploads` | 0091 |
| **Output card** | Terminal output for your next message. A code block adds a card only if it finishes on its own. A `!` command shows a card from the start. | `OutputCard`, `Draft.outputs`, `RunOutput`, `withOutputs`, `commandTags`, `splitCommands`, `SentCommandCard`, `CommandRuns` | 0084, 0148 |
| **Command mode** | Desktop composer mode for text that starts with `!`. The rest runs in a terminal. An output card holds the result for your next message. | `commandMode`, `command_mode.dart`, `runBoxCommand`, `CommandMark` | 0148 |
| **Status card** | The sidebar footer with today’s spend and Nushi’s memory use. | `StatusBar`, `TodaySpend` | 0111, 0136 |
| **Pane** | The main surface on the window background. A side pane is a column within it. | `Pane`, `PaneHeader`, `NushiTheme.windowPad`, `paneGap` | 0111 |
| **Palette** | A picker for chats and actions (⌘K or ⇧⌘P). | `palette.dart`, `AppAction` | |
| **Open file** | A search for files the viewer can open in the chat’s folder (⌘P). | `open_file.dart`, `FindChatFiles` | |
| **Find** | Search within the active chat, Changes, terminal scrollback, file or Mac web view (⌘F). | `Find` (its `FindOrder`: a chat's and a terminal's read newest first), `ChangesFind`, `TerminalFind`, `EditorFind`, `PreviewFind`, `WebFind` (each in a `FindBar`), `FindSlot`, `PageFinder`, `TextMarks` | 0082, 0096, 0143 |
| **Settings** | A dialog over the current view (⌘,). | `settings_modal.dart`, `settings_view.dart`, `SettingsSection`, `Daemon.settingsOpen` | 0053, 0087 |
| **View in the chat's place** | Jira or GitHub beside the sidebar. Esc returns to the chat. | `Place`, `Daemon.go`, `back` | 0053 |
| **Toast** | A temporary message above the main content. The update toast stays in the lower right. | `showToast`, `ToastHost`, `UpdateToast` | 0061, 0128 |
| **Bar** | A strip for a connection, startup or daemon update notice. | `NoticeBar`, `DaemonUpdateBar`, `ConnectionBar`, `BarSlide` | |
| **Jump chip** | The ↓ button that returns to the latest message. "Needs you ↓" indicates a request below the current position. | `JumpChip` | |
| **Notifications** | Mac alerts for requests, completed turns and failures. The Dock badge counts chats that need you. | `alerts.dart` | |

## Review and GitHub

| Term | Meaning | Code | ADR |
|---|---|---|---|
| **Review comment** | A line comment in Changes for the agent or side chat. It stays local until you send it. | `ReviewComment`, `SentComments` | |
| **Send to agent** | Prepare a reply card for a GitHub comment, thread or failed check. **Send N to agent** collects merge blockers. You decide when to send. | `SendToAgent`, `toAgent` | 0059 |
| **Ask to fix** | A notice when checks first fail. It prepares reply cards without sending them. | `ChecksFailedBar`, `ChecksWatch`, `askToFix`, `checksSeen` | 0138 |
| **Fix checks**, **Address** | Fix checks prepares cards for failed checks. Address prepares cards for review threads. | `checkReplies`, `threadReplies` | 0059 |
| **Re-run failed** | Ask GitHub to repeat failed jobs. The label also names cancelled jobs when applicable. | `RerunGitHubChecks` | |
| **Overview** | The first pull request tab. It contains merge status, description, comments, commit trail and side column. | `PullOverview` | 0137 |
| **Comments** (a pull request's) | Reviews and comments in Overview, newest first. Each review groups its threads. Filters include All, Unresolved and Mine. | `PullComments`, `PullThread`, `commentItems` | 0137 |
| **Commit trail** | The newest and oldest commits below Comments. "N additional commits by …" opens Commits. | `CommitTrail`, `PullCommits` | 0137 |
| **Side column** | Read-only activity, reviewers, assignees, labels and participants in Overview. | `PullSide` | 0137 |
| **GitHub view** | The inbox and selected item in place of the chat (⌘G). | `github_view.dart` | 0046 |
| **Inbox** | The GitHub view's three cards: Review requested, My pull requests, Assigned issues. | `ListGitHubInbox`, `github_inbox.dart` | 0046 |
| **Item** (GitHub) | A pull request or an issue in the inbox. | `GitHubItem`, `GitHubRef` | |
| **Pull request card** | A live transcript summary after a tool opens or merges a pull request. Leaving the chat removes it. | `LivePullCard`, `livePullOf`, `ChatPull.live` | 0117 |
| **Link chip** | An issue or pull request URL shown as state, `owner/repo#n` and title. After 400 ms, a **hover card** shows details. Named links keep their text. | `GitHubLinkChip`, `GitHubLinkWords`, `GitHubCard`, `GitHubItems`, `GetGitHubItems` | 0117 |
| **Start work** | Create a worktree chat for an issue or pull request. A Jira link starts as an unsent draft. | `StartChatRequest`, `new_chat_issue.dart`, `putIssueLink` | |
| **Pull request** (a chat's) | One of up to 10 pull requests linked by branch, `gh pr create` or manual selection. The **primary** pull request is the one you started from, or the first one you linked. | `FindChatPull`, `LinkChatPull`, `ChatRecord.Pulls`, `Chat.pulls`, `ChatPull` | 0059, 0117 |
| **Reactions** | GitHub’s eight emoji responses to descriptions and comments. Selecting one adds or removes your reaction on GitHub. | `Reactions`, `reactionKinds`, `ReactGitHub`, `GitHubReaction` | 0137 |
| **Viewed** | Your GitHub review mark for a file. "Changed since last view" means the file changed after you marked it. | `PullViewed`, `ViewedBox`, `ViewedCount`, `FileHead`, `GetGitHubViewed`, `SetGitHubViewed` | 0137 |
| **Pull request tab** | The chat tab with Overview, Commits, Checks and Files changed. It shows the title, `#n`, Merge status and Submit review. | `PullTab`, `GitHubPullPane`, `PullBar`, `StickyPullBar`, `PullHeader`, `PullTitle`, `PullDescription` | 0059, 0137 |
| **Merge status card** | The first card in Overview. It shows whether you can merge, what blocks the merge and the available actions. | `MergeCard`, `mergeHead`, `todo` | 0069, 0137 |
| **Segment** | One part of the merge status card. Checks, Comments and Approvals each show progress and open a list. | `SegmentRow`, `segmentsOf` | 0137 |
| **Finding** (a review bot's) | A Markdown item under a configured heading such as "Must address" in a bot’s latest message. Items on a thread’s lines join that thread. | `readFindings`, `ReviewFinding` | |
| **Findings from review bots** | An optional GitHub setting that selects which bots and headings supply findings for the merge status card. | `githubFindings`, `FindingsGroup` | |
| **PR widget** (Pull request widget) | A details panel widget with one **row** per pull request. Each shows state, title, **CI badge**, `#n +adds −dels` and actions. | `pull_widget.dart`, `PullRow`, `ChecksBadge`, `pullSummary`, `pullsFolded` | 0059, 0117 |
| **Merge button** | The available merge method, auto-merge or queue action on the merge status card. The widget uses **Merge…**. | `MergeButtons`, `mergeView`, `MergeBlocks` | 0069 |
| **Clean up…** | After a merge or closure, choose whether to delete the worktree, local branch or GitHub branch. You can also archive the chat. The dialog lists potential losses. | `showCleanUp`, `CleanUpJob`, `RemoveChatWorktree`, `DeleteChatBranch`, `DeleteGitHubBranch` | 0063 |
| **Restore branch** | Recreate a deleted GitHub branch at the head of the pull request. | `RestoreGitHubBranch` | 0063 |
| **Review thread** | A GitHub line comment and its replies. | `GitHubThread` | |
| **Your review** | Your inline comments on a pull request. **Submit review** sends them with a comment, approval or request for changes. | `GitHubDraft`, `SubmitGitHubReview` | |
| **Check** | A pull request CI result. A failed check opens its annotations and job log. | `GitHubCheck`, `GetGitHubJobLog` | |

## The phone and the relay

| Term | Meaning | Code | ADR |
|---|---|---|---|
| **Remote access** | An optional daemon connection to your relay so a phone can reach it. Off by default. | `features/remote`, `Remote` | 0033, 0034 |
| **Relay** | Your server for the phone’s web app and Noise traffic. It stores no chat data. | `cmd/nushi-relay`, `relay/` | 0033, 0054 |
| **The phone** | Nushi’s web client on the phone’s Home Screen. | `lib/phone/`, `phone_main.dart` | 0054 |
| **Pairing** | Adding a device with a QR code or link, a six-digit code and confirmation on the Mac. | `StartPairing`, `ConfirmPairing`, `Pairing` | 0034, 0054 |
| **Pairing link** | The link inside the QR code. You can paste it on the phone instead of scanning. | | 0054 |
| **Device** | A paired client you can revoke or send a test notification. | `Device`, `RevokeDevice` | 0034 |
| **Remote access reset** | A new remote access key after a manual reset or an unreadable key file. An unreadable key leaves no paired devices. | `RemoteReset`, `Remote.was_reset`, `startOver`, `Reset`, `RemoteResetLine` | 0034, 0159 |
| **Revoke and reset** | [Lost-device recovery](remote.md#if-a-phone-is-lost-or-stolen) that replaces remote access and notification keys. Only confirmed devices connected at reset time and paired before the lost device can stay paired. | `ResetRemote`, `Service.Reset` | 0159 |
| **Paired from somewhere else** | A pairing without **Allow** on this Mac. The device says "Not paired from this Mac" until you confirm **It's mine**. | `Device.unconfirmed`, `MarkDeviceKnown`, `PairingAlerts` | 0159 |
| **Start over** | Replace the keys and require every device to pair again. | `ResetRemote` (no `lost`) | 0159 |
| **Forget this Mac** | Delete the pairing and device key on the phone. | `UnpairThisDevice` | |
| **Notification** (phone) | A Web Push from the daemon describing the event. | `internal/webpush`, `features/remote/push.go` | 0054 |
| **Noise** | The protocol that encrypts traffic end to end between phone and daemon. | `noiseconn`, `packages/noise` | 0034 |

## Settings and integrations

| Term | Meaning | Code | ADR |
|---|---|---|---|
| **Data folder** | Storage for the socket, token, state, transcripts and logs. Defaults to `~/Library/Application Support/Nushi` on Mac. Linux uses `$XDG_DATA_HOME/nushi` or `~/.local/share/nushi`. | `NUSHI_DATA`, `AppInstall.dataFolder` | 0101, 0104 |
| **Settings file** | `User/settings.json` in the data folder. The daemon writes changed preferences as JSON with comments. The file excludes saved state, secrets and grants. | `internal/usersettings` (`list.json`, the one list of settings, written as Dart into `app/lib/gen/settings_list.dart`), `SettingsFileLink`, `WatchSettings`, `EditSettings`, `ReadSettingsText`, `SaveSettingsText` | 0166 |
| **JSON view**; its **Settings** and **JSON** segments | **Settings** shows controls. **JSON** opens the file in the editor with **Problems** below it. **Changed on disk** warns of conflicting edits. | `SettingsJsonToggle`, `SettingsJsonView`, `SettingsJsonEditor`, `SettingsJson`, `SettingsAt.json`, `EditBar` | 0166 |
| **Default settings** | A read-only tab with descriptions, default values and keyboard bindings you can copy. | `defaultSettingsText`, `SettingInfo`, `keyDefaultsLines` | 0166 |
| **Changed** (a setting) | A setting whose current value differs from its default. Its menu can reset it or copy its ID or JSON. | `SettingMarks`, `settingChanged` | 0166 |
| **Suggestions** (settings.json) | Unused keys or possible values at the cursor. Enter or Tab inserts the selection. Esc closes the list. ⌃Space (⌘I on Mac) opens it. | `JsonCompletions`, `JsonCompletionFloat`, `jsonSpotAt`, `settingChoices`, `settingEdit`, `fuzzyScore` | 0166 |
| **Start at login** | A system login item that starts the daemon. The preference is `startup.startAtLogin`. | `login_item.dart`, `login_item_sync.dart` | 0036 |
| **Logs** | `nushid.log` and `app.log` in Settings › Logs & advanced. | `internal/logs` | 0038 |
| **Usage** | Turn counts, input, output, cached tokens, spend and reported account limits on this Mac. Subscription spend estimates the API cost. Counts start with the first retained turn. | `features/usage`, `internal/database`, `GetUsage`, `usage_page.dart`, `usageRange` | 0136 |
| **Shell environment** | Login shell variables that agents inherit at startup. Settings › Agents can refresh them. | `internal/shellenv`, `ShellEnv` | 0048 |
| **MCP server** | A server that supplies tools to an agent. [Scope and switches](mcp-and-skills.md#choose-an-agent-and-scope) depend on `McpShape`. PiG uses `McpShape.user_switch` for user servers. Its project servers require folder trust. | `McpServer`, `McpShape`, `features/mcp`, `claudemcp`, `antemcp`, `pigmcp` | 0021, 0050, 0058 |
| **Scope** | Where a server or skill applies. Scopes include Yours, Project, Local, a plugin or a claude.ai connector. In the assistant’s home, **This assistant only** means project scope (`.mcp.json`). | `McpServer.scope` | 0021 |
| **Skill** | A folder with a `SKILL.md` file that an agent can load. | `Skill`, `features/skills`, `*skills` packages | 0051, 0052 |
| **Shared** | Skills in `.agents/skills` or `~/.agents/skills` that several agents can read. **Link for Claude…** links a skill for Claude. | `SkillAgent`, `LinkSkill` | 0052 |
| **Plugin** | A Claude Code extension with skills, commands, agents or MCP servers. | `Plugin`, `SetPluginOn` | 0051 |
| **Updates** | The daemon’s check for newer releases. | `features/updates`, `UpdateCheck` | 0061 |
| **Update** | Install the new version through Homebrew. The button says "Updating…" during installation and **Retry** after failure. | `InstallUpdate`, `updates.Service.Install`, `internal/homebrew` | 0109 |
| **Beta version** | A GitHub prerelease such as 0.29.0-beta.1. The `nushi@beta` cask tracks these releases. | `updates.Service.Beta`, `homebrew.BetaCask`, `tools/cask.sh` | 0108 |
| **Chosen key** | Your replacement for a default shortcut, including no key. Nushi saves it under `keyboard.shortcuts` in settings.json. | `shortcutKeys`, `keys_in_file.dart`, `Cmd.id`, `key_choice.dart`, `key_rules.dart` | 0146 |
| **Second keys** | Extra shortcuts such as ⇧⌘P for the palette and ⇧⌘] or ⇧⌘[ for tabs. Each requires the default primary shortcut and an unassigned second key. | `nextTabKeysToo`, `previousTabKeysToo`, `paletteKeyToo`, `Cmd.aliasOf`, `aliasBound` | 0146 |
| **Fixed** (keys) | Shortcuts you cannot reassign. Vim mode changes which shortcuts you can edit. See [Keys](chats.md#keys). | `fixedReason`, `_fixed` | 0146 |
| **Jira site** | A Jira Cloud site with your email and an API token in the keychain. | `JiraSite`, `internal/jiracloud` | 0042 |
| **Task list** | The Jira view (⌘J) groups open issues by status or shows a sprint, saved search or JQL result. | `jira_tasks.dart`, `JiraSearch`, `JiraBoard` | 0042 |
| **Move** (Jira) | Change an issue’s status within its workflow. | `TransitionJiraIssue`, `JiraTransition` | |
| **GitHub host** | A GitHub or Enterprise host that uses your gh login or a token you save in the keychain. | `GitHubHost`, `internal/githubapi` | 0045 |

## The assistant

| Term | Meaning | Code | ADR |
|---|---|---|---|
| **Assistant** | One continuous chat with an agent you choose. It keeps memory in files and can run schedules. Enable it in Settings › Assistant. Its pages include Today, To do, Schedules and Memory. `options.json` controls offers. | `features/assistant`, `model.Assistant`, `ChatRecord.Assistant`, `GetAssistant`, `SetAssistant`, `app/lib/assistant/` | 0168 |
| **Home** | The assistant’s working folder, `~/.nushi/assistant`. With `NUSHI_DATA` or before beta 3, it uses `<data>/assistant/home`. It contains `SOUL.md`, `MEMORY.md`, `TODO.md`, `schedules/`, `chat/` and `journal/`. Git history lives in `<data>/assistant/history.git`. | `assistant.HomeFolder`, `assistant.Service.homePath`, `MoveHome`, `internal/gitstore` | 0168 |
| **Roll** | A new agent session within the same assistant chat during idle time. It reads a fresh `AGENTS.md`. The previous session remains available. | `chats.Service.Roll`, `RollFirst`, `rollPending` | 0168 |
| **Schedule** | A file in `schedules/` that specifies a prompt and when to send it. Its **sheet** edits the [schedule](assistant.md#schedules). | `internal/schedulefile`, `features/schedule`, `model.Schedule`, `ScheduleRun`, `ListSchedules`, `RunScheduleNow`, `ScheduleSheet`, `SaveSchedule` | 0168 |
| **Quiet run** | A scheduled reply containing only `<nushi-quiet/>`. The row says "stayed quiet". Nothing appears in the chat, `chat/` or notifications. | `Item.Quiet`, `OutcomeQuiet`, `ScheduledEnd.Quiet` | 0168 |
| **Memory consolidation** | A nightly hidden session that updates the journal and memory. One run is a **consolidation**. The text after `---` in `schedules/dream.md` defines the [consolidation rules](assistant.md#memory-consolidation). **Consolidate now** starts a run immediately. | `dream` throughout: `assistant/dream.go`, `schedule/dream.go`, `chats.Service.RunHidden`, `dreams.json`, `ListDreams` | 0168 |
| **Missed run** | A run that missed its 10-minute allowance or scheduling window. **Run now** starts it manually. Memory consolidation and schedules with `late: run` can run late automatically. | `model.OutcomeMissed`, `model.NoticeMissedRun`, `AddRunOffer`, `schedule/offer.go`, `MissedRunOffer` | 0168 |
| **Undo last consolidation** | Reverse the latest consolidation outside `chat/` while keeping compatible later edits. On conflict, Nushi leaves current files intact and saves earlier versions in `restored/<date>-<the end of its id>/`. [Restore](assistant.md#memory-and-undo) handles `chat/` edits or an unreadable `schedules/dream.md`. | `UndoDream`, `RestoreAssistantFile`, `assistant/undo.go`, `restore.go`, `AssistantMemory` | 0168 |
| **Note** | A document in the assistant’s `notes/` folder. Today lists recent notes. Artifacts can come from anywhere in a chat’s folder. | `ListAssistantNotes`, `assistant/notes.go`, `NotesWatch`, `notes_card.dart` | 0168 |
| **To do** | The assistant’s [task list](assistant.md#to-do) in `TODO.md`. Each line belongs to `# To do`, `## Someday` or `## Done`. Keys include `due`, `from`, `project`, `waiting`, `note` and `done`. Nushi preserves but ignores legacy keys `today`, `step`, `snooze` and `asked`. Project chats can add items via `todo_add`. | `assistant/todo.go`, `todokeys.go`, `todowrite.go`, `todotool.go`, `ListTodo`, `AddTodo`, `ChangeTodo`, `TodoEntry`, `TodoList`, `TodoWatch`, `todo_page.dart`, `todo_add`, the home's `rules/` | 0168 |
| **Item** (To do) | One task with a **title** and **notes**. Its row opens in place. | `todoItem`, `TodoEntry`, `todo_row.dart`, `TodoDetail` | 0168 |
| **Notes of an item** | The editable Markdown body in `todo/<date>-<words>.md`. Quoted chat text stays read-only. The assistant’s separate documents live in `notes/`. | `note:` key, `noteParts`, `todobody.go`, `ChangeTodo` op `body`, `TodoEntry.body`, `TodoEntry.summary` | 0168 |
| **Focus chat** | A fresh session for one task. **Chat about this** opens it without sending a message. The result returns to the main chat as a notice and hidden tag. | `OpenTodoFocus`, `chats/focus.go`, `ChatRecord.Todo`, `assistant/focus.go`, `flowback.go`, `todo_focus.dart`, `focus_head.dart`, the home's `rules/focus.md` | 0168 |
| **Offer** | One of up to three actions at the end of a reply. Selecting a button sends its `<offer>` text as your message. The switch uses `options.json` and `assistant.offers` in settings.json. | `splitOffers`, `OfferRow`, `assistant/offers.go`, `SetAssistantOffers`, `model.Assistant.OffersOff` | 0168 |

## Synonyms and old names

Use the term after the arrow.

- preview (the pane, a file's view) → **file viewer**, in the **Files pane** (ADR 0123). A tool row's Preview keeps its word: it opens one.
- preview tab → **file tab**.
- status bar → **status card** (it left the window's bottom for the sidebar's foot, ADR 0111).
- side question → **side chat** (chosen 2026-10-29: "side chat, since you can go back and forth").
- card (in the details panel) → **widget**. Older ADR titles keep their original wording.
- details pane → **details panel**. Use panel for details and terminals. Use pane for a side pane.
- PR → **pull request** in the UI and docs. Commit messages can use PR.
- Edit as JSON, Show rows (Settings' corner button) → the **Settings** and **JSON** segments (2026-12-10: "Show rows" read oddly). The broken-file notice's and toast's Edit as JSON action keeps its words: it opens the JSON view. The MCP form's Edit as JSON is its own.
- prompt (your message) → **message**. Prompt stays for ACP and "permission prompt".
- prompt box, message box → **composer**. Use "the box" for its text field.
- session, for a chat → **chat**. Session is the agent's.
- unseen → **done** (the chat state's word).
- waiting → **needs you**.
- relay, for a message to a subagent → **message to a subagent**. Relay is the server only.
- shell, for a background command → **background command**. Shell is a terminal's.
- inline, split (diff views) → **unified**, **side by side**. The 2026-11-09 request called it an "inline diff view".
- steer, for the button that stops the turn and sends → **Stop and send** (chosen 2026-10-29). Steering (the agent taking a message into its running turn, as other harnesses use the word) is what **Queue** does when the agent can.
- transition (Jira's API) → **move** in the UI.
- dream, Dream now, Last dream → **memory consolidation**, **Consolidate now**, **Last consolidation** (2026-12-21). Keep dream in code, stored keys, API names (`ListDreams`, `UndoDream`) and paths (`schedules/dream.md`, `dreams.json`). History also keeps "Before dream" and "Dream YYYY-MM-DD".
- unpair → **Forget this Mac** on the phone, **Revoke** on the Mac.
- Open in Finder → **Show in Finder** (it reveals the file).
- Open in the browser, for a GitHub item → **Open on GitHub**.
- omp → **oh-my-pi** in the UI. Use `omp` for the command.
- opencode → **OpenCode** in the UI. Use `opencode` for the command.
- FreeHand (its repository's spelling) → **Freehand** in the UI. Use `freehand` for the command.
- deshi → **Deshi** in the UI. The library and command use `deshi`. A **model provider** in the UI is a connection in code and on disk.
- agy → **Antigravity** in the UI (Google's Antigravity CLI). Use `agy` for the command.
- Nushi Next → **Nushi** (ADR 0018).
- group, for tool rows → **run**.
- To do (the Pull request tab's list), status lights, Your move → the **merge status card** and its **segments** (ADR 0137).
- Activity (Pull request tab) → **Overview** and its **Comments**. Files → **Files changed**.
- Merge control → **merge status card** and its **merge button**.
- Review… → **Submit review**.
- built-in browser → **browser tab**. Only the setting Open local links in built-in browser says it, after Claude desktop's words.

## Renames to do

Keep each proto field’s number and type when you rename it. Record the old name in its comment (ADR 0004 amendment).

- The file viewer still uses `PreviewEntry`, `PreviewFile`, `PreviewBody`, `preview.dart`, `preview_path.dart` and `preview_marks.dart`. The phone keeps the word preview.
- Merge blockers still use `TodoItem`, `todo`, `pull_todo_items.dart` and `pull_lights.dart` (`Mood`, `PullSection`). Reserve **To do** for the assistant’s list. Its Dart types are `TodoEntry`, `TodoList` and `TodoWatch`.

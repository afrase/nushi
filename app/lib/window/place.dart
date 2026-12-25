import 'package:flutter/foundation.dart' show immutable;

/// Settings' sections, in the order the nav lists them (their icons are
/// the nav's, `settings_nav.dart`).
enum SettingsSection {
  general('General'),
  appearance('Appearance'),
  terminal('Terminal'),
  shortcuts('Keyboard shortcuts'),
  history('Chat history'),
  usage('Usage'),
  assistant('Assistant'),
  remote('Remote access'),
  agents('Agents'),
  connections('Model providers'),
  mcp('MCP servers'),
  skills('Skills'),
  jira('Jira'),
  github('GitHub'),
  logs('Logs & advanced');

  new(this.title);

  final String title;
}

/// What shows in the chat's place beside the sidebar: the chat itself, or
/// a view that takes its place. One at a time, so the views can't
/// disagree; the trust card shows over whichever it is. Settings isn't
/// one: it opens over the window ([SettingsAt], ADR 0087). A new place
/// gets its row in `same_screen_test.dart` (what a relaunch brings back),
/// whose switch over these won't compile without it.
@immutable
sealed class Place {
  const new();

  @override
  bool operator ==(Object other) => other.runtimeType == runtimeType;

  @override
  int get hashCode => runtimeType.hashCode;
}

/// The selected chat, or what shows when none is.
final class ChatPlace extends Place {
  const new();
}

/// Settings open over the window at [section] (ADR 0087); [agent] is the
/// row Settings › Agents marks (a chat that couldn't start it sent you
/// there). With [json] the settings file shows in place of the section's
/// rows (Settings' JSON segment, ADR 0166), the nav still on [section],
/// where its Settings segment goes back to; [key] is a setting to show in
/// it (a row's Show in settings.json).
@immutable
final class SettingsAt {
  const new(this.section, {this.agent, this.json = false, this.key});

  final SettingsSection section;
  final String? agent;
  final bool json;
  final String? key;

  @override
  bool operator ==(Object other) =>
      other is SettingsAt &&
      other.section == section &&
      other.agent == agent &&
      other.json == json &&
      other.key == key;

  @override
  int get hashCode => Object.hash(section, agent, json, key);
}

/// The Jira view (⌘J).
final class JiraPlace extends Place {
  const new();
}

/// The GitHub view (⌘G).
final class GitHubPlace extends Place {
  const new();
}

/// The assistant's pages (ADR 0168), as its header's tabs list them: To
/// do (API 173, the Mac's only) second, where a page used daily belongs;
/// it moved Schedules and Memory once, with its release.
enum AssistantPage { today, todo, schedules, memory }

/// The assistant's place (ADR 0168): its one chat's own view, on [page].
/// Two on different pages differ, so Back goes between them and a
/// relaunch comes back on the page.
final class AssistantPlace extends Place {
  const new(this.page);

  final AssistantPage page;

  @override
  bool operator ==(Object other) =>
      other is AssistantPlace && other.page == page;

  @override
  int get hashCode => Object.hash(AssistantPlace, page);
}

import 'package:nushi/composer/attached_files.dart' show mentionsPath;
import 'package:nushi/composer/draft.dart';

/// The exact plain text, destination and agent choices for one first Send.
final class FirstSend {
  const new({
    required this.requestId,
    required this.text,
    required this.folder,
    required this.worktree,
    required this.agent,
    required this.model,
    required this.effort,
  });

  /// Reads what [toJson] wrote. Throws a [FormatException] for anything
  /// `LocalDrafts.prepare` would not have saved.
  factory fromJson(Object? json) {
    if (json
        case {
          'requestId': final String requestId,
          'text': final String text,
          'folder': final String folder,
          'worktree': final bool worktree,
          'agent': final String agent,
          'model': final String model,
          'effort': final String effort,
        }
        when _id.hasMatch(requestId) &&
            text.trim().isNotEmpty &&
            agent.isNotEmpty) {
      return FirstSend(
        requestId: requestId,
        text: text,
        folder: folder,
        worktree: worktree,
        agent: agent,
        model: model,
        effort: effort,
      );
    }
    throw const FormatException();
  }

  /// A fresh 32-digit lowercase hexadecimal ID, independent of the draft ID.
  final String requestId;

  /// The message as it was in the box, not trimmed.
  final String text;

  /// The project folder, or an empty string to request a scratch folder.
  final String folder;
  final bool worktree;
  final String agent;

  /// The model the user picked, or an empty string for no explicit pick.
  final String model;

  /// The effort the user picked, or an empty string for no explicit pick.
  final String effort;

  static final _id = RegExp(r'^[0-9a-f]{32}$');

  Map<String, Object?> toJson() => {
    'requestId': requestId,
    'text': text,
    'folder': folder,
    'worktree': worktree,
    'agent': agent,
    'model': model,
    'effort': effort,
  };
}

/// Whether the message in [draft] is text alone, which is all a first Send
/// takes so far. An attachment still being read counts, as does a file
/// mentioned in the text: its link would be lost.
bool isPlainText(Draft draft) {
  final text = draft.text.text;
  return text.trim().isNotEmpty &&
      draft.cardCount == 0 &&
      !draft.images.busy &&
      !draft.mentions.any((path) => mentionsPath(text, path));
}

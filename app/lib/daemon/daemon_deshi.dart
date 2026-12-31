part of 'daemon.dart';

/// Deshi's settings editor, available locally from API 199.
extension DaemonDeshi on Daemon {
  bool get canPreviewDeshi => !remote && daemonApi >= 199;

  /// Check a local draft without executing it, or render a chosen sample.
  Future<PreviewDeshiPromptResponse> deshiTemplate(
    String text, {
    required bool system,
    required bool render,
    bool plain = false,
    Map<String, String> overrides = const {},
  }) => client.previewDeshiPrompt(
    PreviewDeshiPromptRequest(
      text: text,
      system: system,
      render: render,
      plain: plain,
      overrides: overrides.entries,
    ),
  );
}

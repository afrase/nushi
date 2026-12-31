part of 'daemon.dart';

/// Deshi's settings editor, available locally from API 199.
extension DaemonDeshi on Daemon {
  bool get canPreviewDeshi => !remote && daemonApi >= 199;

  /// Only on request. No sample values or project folder go with it.
  Future<PreviewDeshiGlobalsResponse> deshiGlobals() =>
      client.previewDeshiGlobals(PreviewDeshiGlobalsRequest());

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

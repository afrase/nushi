import 'package:flutter/scheduler.dart';
import 'package:flutter/services.dart';

import 'package:nushi/composer/clipboard_files.dart';

/// The Mac's clipboard for what ⌘V attaches
/// (`macos/Runner/Clipboard.swift`).
const _clipboard = MethodChannel('nushi/clipboard');

/// The Mac's pasteboard's files and picture.
class MacClipboardFiles implements ClipboardFiles {
  const new();

  @override
  Future<List<String>> files() async =>
      await _clipboard.invokeListMethod<String>('files') ?? [];

  @override
  Future<Uint8List?> image({void Function()? onLoading}) async {
    final change = await _clipboard.invokeMethod<int>('imageChange');
    if (change == null) return null;
    if (onLoading != null) {
      onLoading();
      // Paint before AppKit asks the pasteboard owner for the pixels.
      await SchedulerBinding.instance.endOfFrame;
    }
    return await _clipboard.invokeMethod<Uint8List>('image', change);
  }
}

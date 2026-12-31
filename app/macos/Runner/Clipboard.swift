import AppKit

/// What the composer's ⌘V attaches beside its text (lib/composer/clipboard_files_macos.dart),
/// read from a pasteboard on the `nushi/clipboard` channel (AppDelegate).
/// AppKit only, so `make test-window` builds it without Flutter.
enum Clipboard {
  /// The paths of the files on [pasteboard] (Finder's copy). Only file URLs:
  /// a web link (Safari's Copy Link) is an NSURL too, and its path is no file
  /// of the Mac's.
  static func files(_ pasteboard: NSPasteboard = .general) -> [String] {
    let urls = pasteboard.readObjects(forClasses: [NSURL.self], options: [.urlReadingFileURLsOnly: true]) ?? []
    return urls.compactMap { ($0 as? URL)?.path }
  }

  /// Identify a picture without asking its owner to render it. A later
  /// read must not pick up a different copy while the card appears.
  static func imageChange(_ pasteboard: NSPasteboard = .general) -> Int? {
    guard pasteboard.availableType(from: [.string]) == nil,
          pasteboard.canReadObject(forClasses: [NSImage.self], options: nil)
    else { return nil }
    return pasteboard.changeCount
  }

  /// The picture on [pasteboard] as TIFF (a screenshot, Copy Image), or nil.
  /// None when it holds text too: then what was copied is text, and the
  /// picture beside it is that text drawn (Numbers' and Excel's cells carry
  /// a PDF of themselves), which ⌘V pastes as text.
  static func tiff(_ pasteboard: NSPasteboard = .general, change: Int? = nil) -> Data? {
    guard change == nil || change == pasteboard.changeCount,
          pasteboard.availableType(from: [.string]) == nil,
          let image = pasteboard.readObjects(forClasses: [NSImage.self])?.first as? NSImage,
          let tiff = image.tiffRepresentation
    else { return nil }
    return tiff
  }

  /// Only the bytes cross threads. Compressing a screenshot on the main
  /// thread would stall the composer's animation.
  static func png(_ tiff: Data) -> Data? {
    return NSBitmapImageRep(data: tiff)?.representation(using: .png, properties: [:])
  }
}

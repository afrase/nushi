import 'package:crypto/crypto.dart';
import 'package:fixnum/fixnum.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/images/chat_images.dart';
import 'package:nushi/images/image_ref.dart';
import 'package:nushi/images/images.dart';

// Deshi's keepImage names a file by the first 16 bytes of its SHA-256.
// Match the name against this chat's images, never a path on the host.
final _name = RegExp(r'^([0-9a-f]{32})\.(png|jpg|gif|webp)$');

/// Only the session's own img folder, named by Deshi or written out in
/// full. No shell expansion, including for other environment variables.
String? _prefix(Uri uri, String session) {
  if (uri.host.isNotEmpty ||
      uri.hasQuery ||
      uri.hasFragment ||
      uri.scheme.isNotEmpty && uri.scheme != 'file') {
    return null;
  }
  final path = uri.path.split('/');
  if (path.length < 3 || path[path.length - 2] != 'img') return null;
  if (uri.hasAbsolutePath) {
    if (session.isEmpty ||
        path.length < 4 ||
        path[path.length - 4] != 'sessions' ||
        path[path.length - 3] != session) {
      return null;
    }
  } else if (path.length != 3 || path.first != r'$DESHI_CHAT') {
    return null;
  }
  return _name.firstMatch(path.last)?[1];
}

// Small images arrive inline without their hash. Compute it only once,
// and only when looking up a Deshi image or trimming a page.
final _inline = Expando<String>();
String _hash(ImageData image) => image.sha256.isNotEmpty
    ? image.sha256
    : _inline[image] ??= sha256.convert(image.data).toString();

/// Like GetChatResponse.older_images, keep only references when the app
/// lets go of older rows. A later message may still show their pictures.
List<ImageData> trimmedImages(
  List<Item> items,
  int end,
  List<ImageData> older,
) {
  final seen = <String>{};
  final out = <ImageData>[];
  final trimmed = items.reversed
      .skip(items.length - end)
      .expand((i) => i.images.reversed);
  for (final image in trimmed.followedBy(older)) {
    final hash = _hash(image);
    if (!seen.add(hash)) continue;
    out.add(
      isImageRef(image)
          ? image
          : ImageData(
              sha256: hash,
              mimeType: image.mimeType,
              size: Int64(image.data.length),
            ),
    );
    if (out.length == 1000) break;
  }
  return out;
}

/// Show the same attachment as the original tool or message, with the
/// normal on-demand fetch for references (ADR 0099). Null leaves ordinary
/// Markdown paths to their usual handler.
Widget? deshiImage(
  Uri uri,
  String session,
  List<Item> items,
  List<ImageData> older,
  ImageRefs refs,
) {
  final prefix = _prefix(uri, session);
  if (prefix == null) return null;
  for (final image
      in items.reversed.expand((i) => i.images).followedBy(older)) {
    if (!_hash(image).startsWith(prefix)) continue;
    return isImageRef(image)
        ? ImageRef(refs.images, refs.chatId, image, size: 320)
        : ClickableImage(image: attachedImage(image), size: 320);
  }
  return null;
}

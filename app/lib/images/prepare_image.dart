import 'dart:math';
import 'dart:typed_data';
import 'dart:ui' as ui;

import 'package:nushi/gen/nushi/v1/nushi.pb.dart';

/// The longest side an attached image keeps; larger ones are scaled down
/// (Claude scales images past about 1,568 pixels down anyway).
const maxImageSide = 1568;

/// The most an attached image may weigh once encoded; the API's limit is
/// 5 MB of base64.
const maxImageBytes = 3750000;

/// The file types an image can be attached from.
const _imageTypes = ['png', 'jpg', 'jpeg', 'gif', 'webp', 'bmp'];

/// Whether a file's name says it's an image that can be attached.
bool isImageFile(String path) =>
    _imageTypes.contains(path.split('.').last.toLowerCase());

/// The kind of image [bytes] start as, by its file name's ending: PNG
/// (its whole signature), JPEG, GIF (87a or 89a) or WebP, from the bytes
/// and never a file's name; null for anything else.
String? imageKind(List<int> bytes) => switch (bytes) {
  [0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A, ...] => 'png',
  [0xFF, 0xD8, 0xFF, ...] => 'jpg',
  [0x47, 0x49, 0x46, 0x38, 0x37 || 0x39, 0x61, ...] => 'gif',
  [0x52, 0x49, 0x46, 0x46, _, _, _, _, 0x57, 0x45, 0x42, 0x50, ...] => 'webp',
  _ => null,
};

/// An image to attach to a prompt: as it is when it's a PNG, JPEG, GIF or
/// WebP within [maxImageSide] and [maxImageBytes], else scaled down and
/// encoded as PNG. Throws if [bytes] isn't an image Flutter can decode.
Future<ImageData> prepareImage(Uint8List bytes) async {
  final mime = switch (imageKind(bytes)) {
    'jpg' => 'image/jpeg',
    final kind? => 'image/$kind',
    null => null,
  };
  var scale = 1.0;
  while (true) {
    // Encoded ImageDescriptor.width and .height throw on the web. Flutter
    // supplies the dimensions here on both the phone and desktop.
    final buffer = await ui.ImmutableBuffer.fromUint8List(bytes);
    final codec = await ui.instantiateImageCodecWithSize(
      buffer,
      getTargetSize: (width, height) {
        scale = min(scale, maxImageSide / max(width, height));
        if (scale == 1) return const ui.TargetImageSize();
        return ui.TargetImageSize(
          width: max(1, (width * scale).round()),
          height: max(1, (height * scale).round()),
        );
      },
    );
    try {
      if (mime != null && scale == 1 && bytes.length <= maxImageBytes) {
        return ImageData(mimeType: mime, data: bytes);
      }
      final out = await _png(codec);
      if (out.length <= maxImageBytes || scale < 0.1) {
        return ImageData(mimeType: 'image/png', data: out);
      }
    } finally {
      codec.dispose();
    }
    scale *= 0.75;
  }
}

/// Encode the first frame and release it before trying a smaller size.
Future<Uint8List> _png(ui.Codec codec) async {
  final image = (await codec.getNextFrame()).image;
  try {
    final png = await image.toByteData(format: ui.ImageByteFormat.png);
    return png!.buffer.asUint8List();
  } finally {
    image.dispose();
  }
}

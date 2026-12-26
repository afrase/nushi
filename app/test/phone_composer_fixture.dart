import 'dart:convert';
import 'dart:ui' as ui;

import 'package:fixnum/fixnum.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/chats/chat.dart';
import 'package:nushi/composer/attached_files.dart';
import 'package:nushi/composer/composer.dart' show Composer;
import 'package:nushi/controls/settled.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/phone/phone.dart';

import 'fake_daemon.dart';

// The phone's box on the invented conversation: with an agent's options,
// a draft with cards on it, and messages queued.

/// An idle chat's status.
ChatStatus fernIdle() => ChatStatus();

/// Claude's mode and model, as a chat has them.
List<ConfigOption> fernConfig() => [
  ConfigOption(
    id: 'mode',
    name: 'Mode',
    category: 'mode',
    type: 'select',
    current: 'auto',
    values: [
      ConfigValue(value: 'auto', name: 'Auto'),
      ConfigValue(value: 'plan', name: 'Plan'),
    ],
  ),
  ConfigOption(
    id: 'model',
    name: 'Model',
    category: 'model',
    type: 'select',
    current: 'fern-large',
    values: [
      ConfigValue(value: 'fern-large', name: 'Fern Large'),
      ConfigValue(value: 'fern-small', name: 'Fern Small'),
    ],
  ),
];

/// A small picture.
final List<int> _picture = base64Decode(
  'iVBORw0KGgoAAAANSUhEUgAAAGAAAAA8CAIAAAAWtijjAAAAh0lEQVR42u3XsQ2AIABEUTayJ1'
  'aMw0AUlk7mAMSCCVyA0GmCvORP8IpLLsQ9aVBAAAgQIECAAAECpC5QvZsGAQIECBAgQIDWBirH'
  '+csAAQI0B5CRFiBAgAABAgQIkAABmgVoy9dnAQIECBAgQIAAAQIECBAgZxWQAAECBAgQIECAAF'
  'EABOjFHhjA0K5ShWj9AAAAAElFTkSuQmCC',
);

/// Messages waiting for the agent's next chance.
List<QueuedMessage> fernQueue([int count = 2]) => [
  for (final (i, words) in [
    'Then run the timer’s own tests too, all of them',
    'And say what changed',
    'The moss wants water less often than the ferns do',
    'Leave the herbs out',
  ].take(count).indexed)
    QueuedMessage(id: 'q$i', text: words),
];

/// The chat open on [phone].
ChatState fernState(Phone phone) => phone.daemon!.chats['fern']!;

final _seqs = Expando<int>();

/// What the daemon says of the chat next.
Future<void> says(
  WidgetTester tester,
  FakeDaemon fake, {
  List<ConfigOption>? config,
  List<QueuedMessage>? queue,
  ChatStatus? status,
  List<Command>? commands,
}) async {
  void emit(EventsResponse e) => fake.emit(
    e
      ..chatId = 'fern'
      ..seq = Int64(_seqs[fake] = (_seqs[fake] ?? 0) + 1),
  );
  if (config != null) {
    emit(EventsResponse(config: ChatConfig(options: config)));
  }
  if (queue != null) emit(EventsResponse(queue: ChatQueue(messages: queue)));
  if (status != null) emit(EventsResponse(status: status));
  if (commands != null) {
    emit(EventsResponse(commands: ChatCommands(commands: commands)));
  }
  await settled(tester);
}

/// The box's field.
final Finder boxField = find.descendant(
  of: find.byType(Composer),
  matching: find.byType(TextField),
);

Future<void> write(WidgetTester tester, String words) async {
  await tester.enterText(boxField, words);
  await settled(tester);
}

/// A reply, a file and a picture on the draft.
Future<void> attachAll(WidgetTester tester, Phone phone) async {
  final draft = fernState(phone).draft;
  draft.replies.value = [
    (quote: 'It’s four lines in nextRun().', text: 'Which four?', from: ''),
  ];
  draft.files.value = [
    const AttachedFile(name: 'watering-log.txt', size: 2048),
  ];
  draft.images.value = [ImageData(mimeType: 'image/png', data: _picture)];
  await tester.pump();
  // Its picture is decoded outside the test's clock.
  await tester.runAsync(
    () => Future<void>.delayed(const Duration(milliseconds: 60)),
  );
  await tester.pumpAndSettle();
}

/// A picture [width] by [height], drawn outside the test's clock.
Future<ImageData> picture(WidgetTester tester, int width, int height) async {
  final data = await tester.runAsync(() async {
    final recorder = ui.PictureRecorder();
    Canvas(recorder)
      ..drawColor(const Color(0xFF9AA5B1), BlendMode.src)
      ..drawCircle(
        Offset(width / 2, height / 2),
        width / 3,
        Paint()..color = const Color(0xFF2F6FDE),
      );
    final image = await recorder.endRecording().toImage(width, height);
    final png = await image.toByteData(format: ui.ImageByteFormat.png);
    image.dispose();
    return png!.buffer.asUint8List();
  });
  return ImageData(mimeType: 'image/png', data: data);
}

/// [images] on the draft, decoded.
Future<void> attachImages(
  WidgetTester tester,
  Phone phone,
  List<ImageData> images,
) async {
  fernState(phone).draft.images.value = images;
  await tester.pump();
  await tester.runAsync(
    () => Future<void>.delayed(const Duration(milliseconds: 60)),
  );
  await settled(tester);
}

/// What [fake] was asked to send, and to stop.
({List<SendPromptRequest> sent, List<CancelTurnRequest> stopped}) asked(
  FakeDaemon fake,
) => (
  sent: [...fake.calls.whereType<SendPromptRequest>()],
  stopped: [...fake.calls.whereType<CancelTurnRequest>()],
);

/// Waits as long as a button that has just come, or moved, takes no tap
/// (`controls/settled.dart`).
Future<void> settled(WidgetTester tester) async {
  await tester.pumpAndSettle();
  await tester.pump(Settled.wait);
  await tester.pumpAndSettle();
}

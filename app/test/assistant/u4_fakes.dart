import 'package:nushi/gen/nushi/v1/nushi.pb.dart';

import '../assistant_fixture.dart';
import '../fake_daemon.dart';
import '../fixture_now.dart';

// The assistant's offers and missed-run notices (ADR 0168, beta 2) for
// FakeDaemon: a morning reply ending with its offers, the user's press
// of one, and a schedule's missed run offered in the chat. Invented.

/// The first of [morningOffers], the one [U4Fakes.offerPressed] sends.
const prepOffer = 'Prep notes for the 1:1 with Ben';

/// The offers the morning reply ends with.
const List<String> morningOffers = [prepOffer, 'Draft the seed order for Cai'];

/// The morning reply's words, before its offers.
const morningWords =
    'Good morning. Three things today:\n\n'
    '- 10:00 garden club call\n'
    '- 13:30 1:1 with Ben\n'
    '- 16:00 seed order with Cai\n\n'
    'Ben sent the plot plan last night.';

/// The text of a missed run's notice, as the daemon words it.
const missedText = 'Friday wrap-up did not run at 16:00. Run it now?';

/// A scheduled turn's user message (Morning prep's, at 08:47 today).
Item _scheduled(String id, String name, Duration ago) => Item(
  id: id,
  kind: ItemKind.ITEM_KIND_USER_MESSAGE,
  text: 'Look over today and say what needs me.',
  scheduled: name,
  sent: msAgo(ago),
);

/// The morning reply, ending with [offers], one per line.
Item morningReply({List<String> offers = morningOffers}) => Item(
  id: 'u4-m1',
  kind: ItemKind.ITEM_KIND_AGENT_MESSAGE,
  text: [
    morningWords,
    '',
    for (final o in offers) '<offer>$o</offer>',
  ].join('\n'),
  sent: msAgo(const Duration(hours: 1)),
);

/// The missed run of the schedule in `friday-wrap-up.md`, offered.
Item missedRun() => Item(
  id: 'u4-n1',
  kind: ItemKind.ITEM_KIND_NOTICE,
  status: 'missed_run',
  text: missedText,
  scheduled: 'Friday wrap-up',
  options: [Option(id: 'friday-wrap-up.md', name: 'Run now')],
);

/// FakeDaemon's states for U4's tests.
extension U4Fakes on FakeDaemon {
  /// The assistant on, its chat ending with Morning prep's run and its
  /// reply with [offers].
  void morningWithOffers({List<String> offers = morningOffers}) {
    withAssistant(this);
    assistantChatItems = [
      ...assistantItems(),
      _scheduled('u4-s1', 'Morning prep', const Duration(hours: 1)),
      morningReply(offers: offers),
    ];
  }

  /// The user pressed [prepOffer]: its message, and the reply to it.
  void offerPressed() => assistantChatItems = [
    ...assistantChatItems,
    userSays('u4-u1', prepOffer),
    agentSays('u4-m2', 'Here are the notes for Ben.'),
  ];

  /// The chat ends with Friday wrap-up's missed run, offered.
  void missedOffered() =>
      assistantChatItems = [...assistantChatItems, missedRun()];

  /// Friday wrap-up ran after its offer: its scheduled message.
  void missedRan() => assistantChatItems = [
    ...assistantChatItems,
    _scheduled('u4-s2', 'Friday wrap-up', Duration.zero),
  ];
}

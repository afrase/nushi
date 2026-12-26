import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';

import 'fake_daemon.dart';
import 'from_chat_fixture.dart' show bakery, chatAsk, chatCall;
import 'harness.dart';

// A tidy-up of chats (ADR 0174), invented: "Shop tidy", in the bakery's
// project, archives, brings back, deletes and changes the others.

/// The chats Shop tidy (`tidy`) works on, by id.
const shopChats = {
  'price': 'Price labels',
  'photos': 'Menu photos',
  'rye': 'Rye test',
  'hours': 'Opening hours page',
  'flour': 'Flour order sheet',
  'window': 'Window display plan',
  'till': 'Till receipt wording',
  'buns': 'Bun shelf labels',
  'news': 'Spring newsletter',
  'allergens': 'Allergen list for the menu page',
  'sundays': 'Sunday shifts',
  'boxes': 'Cake box sizes',
  'oven': 'Oven timer',
};

/// The app on Shop tidy with [items], beside the chats of [shopChats].
Future<(FakeDaemon, Daemon)> openTidy(
  WidgetTester tester,
  List<Item> items, {
  Size size = const Size(1700, 900),
  Brightness? brightness,
}) async {
  final fake = tidyDaemon(items);
  final d = await openApp(tester, fake, size: size, brightness: brightness);
  d.select('tidy');
  await tester.pumpAndSettle();
  return (fake, d);
}

FakeDaemon tidyDaemon(List<Item> items) => FakeDaemon([
  chat('tidy', 'claude', 'Shop tidy', folder: bakery),
  for (final (i, MapEntry(:key, :value)) in shopChats.entries.indexed)
    chat(key, 'claude', value, folder: bakery, age: 10 + i),
])..chatItems['tidy'] = items;

/// What an answer says of chat [id], with [more].
Map<String, Object> said(String id, [Map<String, Object> more = const {}]) => {
  'id': id,
  'title': shopChats[id] ?? 'Shop tidy',
  ...more,
};

Item archivedOne() => chatCall(
  'one',
  'chats_archive',
  {
    'ids': ['price'],
  },
  result: {
    'changed': [
      said('price', {'unread': true}),
    ],
  },
);

/// Twelve archived, two of them unread, and one left alone.
Item archivedTwelve() => chatCall(
  'twelve',
  'chats_archive',
  {'ids': shopChats.keys.toList()},
  result: {
    'changed': [
      for (final id in shopChats.keys)
        if (id != 'oven')
          said(id, {if (id == 'photos' || id == 'sundays') 'unread': true}),
    ],
    'left': [
      said('oven', {'why': 'it is working'}),
    ],
  },
);

Item broughtBack() => chatCall(
  'back',
  'chats_archive',
  {
    'ids': ['rye'],
    'archived': false,
  },
  result: {
    'changed': [said('rye')],
  },
);

Item archivedItself() => chatCall(
  'self',
  'chats_archive',
  {},
  result: {
    'changed': [
      said('tidy', {'later': true}),
    ],
  },
);

/// Three deleted that the app no longer has: files went with one, and the
/// worktree of another stays.
Item deletedThree() => chatCall(
  'gone',
  'chats_delete',
  {
    'ids': ['draft', 'proof', 'notes'],
  },
  result: {
    'deleted': [
      {'id': 'draft', 'title': 'Menu draft', 'files': 3},
      {
        'id': 'proof',
        'title': 'Rye proofing',
        'unread': true,
        'worktrees': [
          {
            'path': '/Users/me/worktrees/bakery-site/rye-proofing',
            'branch': 'nushi/rye-proofing',
            'used_by': ['Rye test'],
          },
        ],
      },
      {'id': 'notes', 'title': 'Oven notes'},
    ],
  },
);

Item putOnOpus() => chatCall(
  'opus',
  'chats_update',
  {
    'ids': ['buns'],
    'model': 'opus',
    'effort': 'high',
  },
  result: {
    'changed': [
      said('buns', {
        'was': {'model': 'sonnet', 'effort': 'medium'},
      }),
    ],
  },
);

/// Three pinned and put on another model: one once its turn ends, one of them
/// only pinned.
Item changedThree() => chatCall(
  'three',
  'chats_update',
  {
    'ids': ['price', 'rye', 'oven'],
    'pinned': true,
    'model': 'opus',
  },
  result: {
    'changed': [
      for (final id in ['price', 'rye'])
        said(id, {
          'was': {'pinned': false, 'model': 'sonnet'},
          if (id == 'rye') 'later': true,
        }),
      said('oven', {
        'was': {'pinned': false},
      }),
    ],
    'left': [
      said('oven', {'why': "its agent couldn't start"}),
    ],
  },
);

Item failedArchive() => chatCall(
  'no',
  'chats_archive',
  {
    'ids': ['oven'],
  },
  status: 'failed',
  result: 'Nothing was archived. “Oven timer”: it is working.',
);

/// Every kind of row, a few words of the agent's between them.
List<Item> tidyRows() => [
  userSays('u1', 'Tidy up the shop chats. Most of them are done.'),
  archivedOne(),
  agentSays('m1', 'That one was easy. Now the rest.'),
  archivedTwelve(),
  agentSays('m2', 'The rye test is still needed, so it is back.'),
  broughtBack(),
  agentSays('m3', 'The three drafts can go for good, as you said.'),
  deletedThree(),
  agentSays('m4', 'And the changes you asked for.'),
  putOnOpus(),
  agentSays('m5', 'Next the shelf.'),
  changedThree(),
  agentSays('m6', 'One more try with the oven timer.'),
  failedArchive(),
  agentSays('m7', 'It still works, so it stays. This chat is done too.'),
  archivedItself(),
];

/// A prompt for each: three chats, all thirteen, a delete that also ends
/// what runs, and two changes at once.
List<Item> tidyAsks() => [
  userSays('u1', 'Tidy up the shop chats. Ask before each step.'),
  chatAsk('p1', 'chats_archive', {
    'ids': ['price', 'photos', 'rye'],
  }),
  chatAsk('p2', 'chats_delete', {'ids': shopChats.keys.toList(), 'stop': true}),
  chatAsk('p3', 'chats_update', {
    'ids': ['buns'],
    'color': 'amber',
    'model': 'opus',
  }),
];

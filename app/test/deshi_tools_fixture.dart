import 'dart:convert';

import 'package:nushi/gen/nushi/v1/nushi.pb.dart';

import 'fake_daemon.dart';

// A Deshi chat that uses Nushi's tools, invented: a bakery's site, looked
// at beside the chat and served, with a question on the way.

/// A look at what [tool] of Nushi's does, as the daemon gives it.
Item lookedUp(String id, String tool, String about) => Item(
  id: id,
  kind: ItemKind.ITEM_KIND_TOOL_CALL,
  tool: 'mcp',
  toolKind: 'search',
  title: 'Looked up $tool in nushi',
  status: 'completed',
  text: about,
);

/// A call to [tool] of Nushi's, as the daemon gives Deshi's.
Item deshiCall(
  String id,
  String tool,
  Map<String, Object> arguments, {
  String status = 'completed',
  String text = '',
}) => mcpCall(id, 'nushi', tool, arguments, status: status, text: text)
  ..tool = 'mcp'
  ..title = '$tool (nushi)'
  ..rewindable = true
  ..forkable = true;

/// Deshi's call to ask the user, [answers] what it read once it was
/// answered.
Item asks(String id, {String answers = '', String status = 'completed'}) =>
    deshiCall(
      id,
      'ask',
      {
        'questions': [
          {'question': 'Which loaf goes on the front page?'},
        ],
      },
      status: status,
      text: answers,
    );

/// The card of a question that [call] asks, over [fields].
Item asked(
  String id,
  String text,
  List<Field> fields, {
  String call = '',
  String status = 'pending',
}) => Item(
  id: id,
  kind: ItemKind.ITEM_KIND_QUESTION,
  status: status,
  text: text,
  fields: fields,
  questionCall: call,
);

/// Question [n] of a card with [options], and the box for the user's own
/// words beside them; without options the field is the box.
List<Field> question(
  int n,
  List<Option> options, {
  String title = '',
  String about = '',
  bool several = false,
  List<String> values = const [],
  String own = '',
}) => [
  Field(
    id: 'question_$n',
    title: title,
    description: about,
    type: options.isEmpty
        ? FieldType.FIELD_TYPE_TEXT
        : several
        ? FieldType.FIELD_TYPE_CHOICES
        : FieldType.FIELD_TYPE_CHOICE,
    options: options,
    values: values,
  ),
  if (options.isNotEmpty)
    Field(
      id: 'question_${n}_custom',
      title: 'Other',
      type: FieldType.FIELD_TYPE_TEXT,
      otherFor: 'question_$n',
      note: !several,
      values: [if (own.isNotEmpty) own],
    ),
];

/// An option named [name], which is its id too.
Option option(String name, {String about = '', String preview = ''}) =>
    Option(id: name, name: name, description: about, preview: preview);

/// The rows of a turn that looks a tool up, shows a page, serves the site
/// and starts a chat ('p').
List<Item> toolRows() => [
  userSays('u1', 'Show me the front page and split off the price labels.'),
  lookedUp('l1', 'show', 'Shows a file or a page beside the chat.'),
  deshiCall('t1', 'show', {
    'path': 'site/index.html',
  }, text: 'It shows beside the chat.'),
  agentSays('m1', 'The page is beside the chat. I start its server too.'),
  deshiCall('t2', 'preview_start', {'name': 'site'}, text: 'Ready.'),
  agentSays('m2', 'The price labels get a chat of their own.'),
  deshiCall(
    't3',
    'chat_new',
    {'text': 'Reprint the labels.', 'title': 'Price labels'},
    text: jsonEncode({
      'id': 'p',
      'project': '/Users/me/bakery-site',
      'title': 'Price labels',
    }),
  ),
  agentSays('m3', 'Both are on their way.'),
];

/// A layout drawn with characters, as models write them without a fence.
const drawnLayout =
    '┌──────────────┐\n'
    '│  Rye, 4.20   │\n'
    '├──────┬───────┤\n'
    '│ Bake │ Order │\n'
    '└──────┴───────┘';

/// A preview that only says something, in two paragraphs.
const paragraphs =
    'Everything stays on the page that is already there, so nothing changes '
    'for those who know the bakery.\n\n'
    'It costs nothing more, and the opening hours stand under the loaves as '
    'they do now.';

/// A question written where its short title goes.
const longTitle =
    'Which of the loaves should stand on the front page of the bakery';

/// A preview longer than any place for it.
final String longPreview =
    'The whole list, **one loaf a line**:\n\n'
    '${[for (var i = 1; i <= 40; i++) '- Loaf $i'].join('\n')}';

/// The card with everything that `ask` can send: four questions, one pick
/// and several, descriptions, previews, and one without options.
Item fourQuestions({String call = '', String status = 'pending'}) {
  final done = status == 'answered';
  return asked(
    'q',
    'Please answer the following questions.',
    [
      ...question(
        0,
        [
          option(
            'One loaf',
            about: 'Recommended: it loads fastest',
            preview: drawnLayout,
          ),
          option(
            'A grid',
            about: 'Every loaf at once',
            preview: '```html\n<ul class="loaves">\n  <li>Rye</li>\n</ul>\n```',
          ),
          option('The whole list', preview: longPreview),
          option('Nothing yet', about: 'Only the opening hours'),
        ],
        title: 'Front page',
        about: 'What goes on the front page?',
        values: [if (done) 'One loaf'],
        own: done ? 'with its price' : '',
      ),
      ...question(
        1,
        [option('Rye'), option('Spelt', about: 'Sells out by noon')],
        title: 'Loaves',
        about: 'Which loaves can be ordered?',
        several: true,
        values: [
          if (done) ...['Rye', 'Spelt'],
        ],
      ),
      ...question(
        2,
        const [],
        title: 'Question 3',
        about: 'What is the shop called?',
        values: [if (done) 'The Meadow Bakery'],
      ),
      ...question(
        3,
        [option('Now'), option('Tonight', about: 'After the shop closes')],
        title: 'When',
        about: 'When does it go live?',
        values: [if (done) 'Tonight'],
      ),
    ],
    call: call,
    status: status,
  );
}

/// One question whose options have a preview each: the first question of
/// [fourQuestions] alone.
Item previewed({
  List<Option>? options,
  bool several = false,
  List<String> values = const [],
}) => asked(
  'q',
  'What goes on the front page?',
  question(
    0,
    options ??
        fourQuestions().fields.first.options.map((o) => o.deepCopy()).toList(),
    several: several,
    values: values,
  ),
  status: values.isEmpty ? 'pending' : 'answered',
);

/// A question that only the user's own words answer.
Item openQuestion({String own = ''}) => asked(
  'q',
  'What is the shop called?',
  question(0, const [], values: [if (own.isNotEmpty) own]),
  status: own.isEmpty ? 'pending' : 'answered',
);

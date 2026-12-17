/// What a Markdown link's destination points at, as a click opens it
/// (`AgentMarkdown`): every kind has an effect, and one Nushi can't open
/// says so.
sealed class LinkTarget {
  const new();
}

/// An http or https address with a host: a browser tab or the browser.
final class WebTarget extends LinkTarget {
  const new(this.url);
  final Uri url;
}

/// A `mailto:` address: the mail app.
final class MailTarget extends LinkTarget {
  const new(this.url);
  final Uri url;
}

/// A file, opened as a tool row's file is (the chat's preview, in its
/// Files pane): [path] is absolute, from the home folder (`~/`), or
/// relative to the chat's folder, its
/// percent escapes decoded, a line after it (`:12`, `#L12`), a fragment
/// and a query taken off, as the preview opens a file at its top.
final class FileTarget extends LinkTarget {
  const new(this.path);
  final String path;
}

/// What Nushi doesn't open: another scheme (`sandbox:`, `attachment:`,
/// `javascript:`, an app's own), a `file:` address on another host, an
/// anchor, or nothing. [href] is the link's as written.
final class OtherTarget extends LinkTarget {
  const new(this.href);
  final String href;
}

/// A scheme at the start of a destination (`https:`, `sandbox:`).
final _scheme = RegExp('^([a-zA-Z][a-zA-Z0-9+.-]*):');

/// A file's name with a line, and maybe a column, after it
/// (`README.md:12`), which reads as a scheme and isn't one.
final _nameAndLine = RegExp(r'^[^/:?#]+:\d+(?::\d+)?$');

/// A % that starts no escape.
final _lonePercent = RegExp('%(?![0-9A-Fa-f]{2})');

/// A line and column at a path's end.
final _line = RegExp(r':\d+(?::\d+)?$');

/// What [href], a Markdown link's destination, points at. The Markdown
/// parser gives it percent-encoded (a space as `%20`); a file's path is
/// decoded once.
LinkTarget linkTarget(String href) {
  final h = href.trim();
  if (h.isEmpty || h.startsWith('#')) return OtherTarget(href);
  final scheme = _scheme.firstMatch(h)?[1]?.toLowerCase();
  if (scheme == null || _nameAndLine.hasMatch(h)) {
    return _file(h.split(RegExp('[?#]')).first) ?? OtherTarget(href);
  }
  final uri = Uri.tryParse(h);
  return switch (scheme) {
    'http' || 'https' when uri != null && uri.host.isNotEmpty => WebTarget(uri),
    'mailto' when uri != null && uri.path.contains('@') => MailTarget(uri),
    'file' when uri != null && (uri.host.isEmpty || uri.host == 'localhost') =>
      _file(uri.path) ?? OtherTarget(href),
    // file://~/a.html: the home folder's, as the path ~/a.html.
    'file' when uri != null && uri.host == '~' =>
      _file('~${uri.path}') ?? OtherTarget(href),
    _ => OtherTarget(href),
  };
}

/// [encoded], a path still percent-encoded, as a [FileTarget]: decoded, its
/// line taken off; null when nothing's left.
FileTarget? _file(String encoded) {
  var path = encoded; // a lone %, or bytes that aren't UTF-8: as written
  if (!_lonePercent.hasMatch(encoded)) {
    try {
      path = Uri.decodeComponent(encoded);
    } on FormatException {
      // as written
    }
  }
  path = path.replaceFirst(_line, '');
  return path.isEmpty ? null : FileTarget(path);
}

/// [text] cut in the middle to [max] characters at most, its start (a
/// web address's host) and its end (the file's name) kept, [start] of
/// the room the start's: a link's target in a tooltip or a toast.
String middleCut(String text, {int max = 80, double start = 0.6}) {
  if (text.length <= max) return text;
  final head = (max * start).round();
  return '${text.substring(0, head)}…'
      '${text.substring(text.length - (max - head - 1))}';
}

/// A web address as a link's tooltip shows it, which is there to show
/// where the link really goes: its scheme, its whole host (as [Uri] has
/// it: letters past ASCII percent-escaped, so one that looks like another
/// name doesn't pass as it) and its port, never cut, a long host wrapping
/// in the tooltip instead; then its path, query and fragment, cut in the
/// middle past [max] characters in all, more of their end kept (the
/// file's name). A user name before the host is
/// left out, and a second line says so: shown, it could read as the host
/// (`https://bakery.example@other.example`).
String webTip(Uri url, {int max = 80}) {
  final host = url.host.contains(':') ? '[${url.host}]' : url.host;
  final origin = '${url.scheme}://$host${url.hasPort ? ':${url.port}' : ''}';
  final rest = [
    url.path,
    if (url.hasQuery) '?${url.query}',
    if (url.hasFragment) '#${url.fragment}',
  ].join();
  final room = max - origin.length;
  final shown =
      origin +
      (rest.length <= room
          ? rest
          : middleCut(rest, max: room < 24 ? 24 : room, start: 0.4));
  return url.userInfo.isEmpty
      ? shown
      : '$shown\nA user name before the host is left out.';
}

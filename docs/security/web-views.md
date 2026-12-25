# Web views, previews and diagrams

[Security notes](../security.md)

### Browser tabs: what a tab loads

A Mac browser tab uses WKWebView. Sites can run scripts and use the network.

- **Runs:** `browserNavigation` allows HTTP, HTTPS and `about:blank` in the main frame, subject to the local network rules below. Links, redirects and `location` changes load in the tab.
- **Limits:** All frames reject `file:` requests. A typed file address opens a preview through the daemon's file watch, as in Files.
  - Subframes can load other sites, `data:` and `about:srcdoc`. The main frame rejects other schemes such as `zoommtg:`.
  - `mailto:` opens Mail only within a second of a pointer press in a web view. Keys do not count because page scripts see Space and Return while you type.
  - The address field ignores nonaddresses without sending searches. Nushi registers no script message handlers, JavaScript channels or console handler.
  - Nushi disables `javaScriptCanOpenWindowsAutomatically`. Targeted links reuse the tab.
- **See:** [ADR 0094](../adr/0094-browser-tabs-for-local-web-servers.md), `Browser.swift`.

### Browser tabs: the local-network block

WebKit lacks a built-in private network check. Nushi adds rules to keep remote sites from reaching this Mac and local devices. They do not apply in Safari.

- **Limits:** Before the first load, `localNetworkRules` in `browser_local.dart` and `LocalNetwork` in `Browser.swift` install content rules. Failure blocks all loads.
  - Rules cover frames, scripts, images, fetch, XHR and WebSockets, including addresses with usernames or trailing dots.
  - Local top-level pages, including dev servers, and sites you allow retain full network access. Tabs discard outdated compilation results so removing a site takes effect.
  - These addresses count as local.

  ```
  localhost, *.localhost, 127.0.0.0/8, [::1]   loopback
  0.0.0.0/8, [::]                               reach this Mac
  10.0.0.0/8
  172.16.0.0/12
  192.168.0.0/16
  100.64.0.0/10                                 carrier-grade NAT, where a VPN mesh such as Tailscale puts its devices
  169.254.0.0/16                                a cloud's metadata server among them
  fc00::/7
  fe80::/10
  [::ffff:…]
  *.local
  ```

#### Probe results

On 2026-11-06, a probe used `http://public.example/` and loopback servers that logged requests.

- The rules blocked image requests to `127.0.0.1`, `localhost`, `localhost.`, `app.localhost` and `[::1]`, including requests with usernames.
- They blocked fetch, XHR, frames and WebSockets to localhost. Both an allowed site and a page at `127.0.0.1` could make all these requests.
- Typing localhost worked. A script's `location` change also passed the content rules, so Nushi checks navigation separately.

- **Not covered:** The probe omitted subresource redirects to local addresses. Apple says WebKit checks redirect targets. Worker and service worker requests and their top-level URL matching remain untested.
  - Public names can resolve locally (`127.0.0.1.nip.io`, `localtest.me` or DNS rebinding). WebRTC ICE and STUN also fall outside the rules.
  - Dev servers should check `Host` and `Origin`.
- **See:** [ADR 0094](../adr/0094-browser-tabs-for-local-web-servers.md).

### Browser tabs: sites let through to the local network

- **Writes:** `app.json` stores hostnames in `localNetworkSites`, each with its own `unless-top-url` pattern.
- **Limits:** In ⋯, Local network access adds or removes the current host. Local pages always show Allowed. Hosts the rules cannot represent always show Blocked.
  - Manage allowed sites… lists removable hosts and asks before clearing all. It also accepts typed addresses through `addressOf` and `siteToAllow` in `allowed_sites.dart`.
  - Local addresses need no entry. Unsupported hosts fail validation. No other action adds sites.
- **See:** [ADR 0094](../adr/0094-browser-tabs-for-local-web-servers.md).

### Browser tabs: a site's page navigating to a local address

WebKit treats a main-frame destination as its own top page. Content rules alone would let remote sites navigate to local addresses.

- **Limits:** `browserNavigation` blocks such links, forms, redirects and scripted `location` or `history` changes. The pane explains the refusal.
  - Exceptions cover addresses you type, links you open from chats and the specific history item for Back, Forward or Reload.
  - Each exception lasts one second and requires the same address and navigation kind (`NavigationSource`). Back or Forward without an item requests nothing.
  - `CommitWatch` in `Browser.swift` records each main-frame `WKNavigationType`. `historyItem` identifies the target. A concurrent script receives no blanket permission.
  - Nushi checks the last committed page, ignoring pending typed addresses. For redirects it checks the redirecting address, even if a local page originally opened that site.
  - WebKit exposes redirects through the private `_isRedirect` flag. When unavailable, Nushi applies the stricter rule for the visible page and pending load.
  - A probe checked navigation kinds and redirect flags for typed addresses, redirects, Back, Reload and scripted `location` changes.
- **See:** [ADR 0094](../adr/0094-browser-tabs-for-local-web-servers.md), `Browser.swift`.

### Browser tabs: the address bar

WebKit reports the destination as soon as navigation starts. A page could otherwise leave its form visible under a different site's address while a request stalls.

- **Limits:** `PageAddress` uses the visible page. `CommitWatch` in `Browser.swift` forwards navigation delegate calls to the plugin and reports commits. Tabs without a watch load nothing.
  - Between commits, the address can change only within the visible page's origin.
  - Tabs reject typed and linked addresses containing usernames. The bar and error headings omit usernames.
  - Outside keyboard focus, the bar emphasizes the host and truncates long hosts from the left to preserve the ending.
  - Plain HTTP pages show "Not secure" (`notSecure`) except on this Mac, including `*.localhost`. Titles and addresses show control and bidirectional marks visibly.
- **See:** [ADR 0094](../adr/0094-browser-tabs-for-local-web-servers.md).

### Browser tabs: plain http

- **Limits:** `NSAllowsArbitraryLoadsInWebContent` in `Info.plist` exempts all web views from App Transport Security. Without it, a probe failed to load `example.com` over HTTP with error -1022.
  - Apple already exempts localhost, IP addresses, unqualified names and `.local` names.
  - File and diagram previews keep the main frame on the file or mermaid.html. Only subresources gain HTTP access there.
- **See:** [ADR 0094](../adr/0094-browser-tabs-for-local-web-servers.md).

### Browser tabs: certificates, sign-in prompts, downloads and permissions

- **Limits:** Nushi leaves `setOnSSlAuthError` unset. WebKit rejects untrusted certificates without an override. The pane shows the failing address, certificate warning and WebKit reason.
  - A probe observed error -1202 for expired and self-signed certificates.
  - Default Basic authentication fails. Nushi declares neither camera nor microphone access to macOS and refuses both requests.
- **Not covered:** The plugin lacks downloads. An unsupported response should stop loading, but the probe did not test this or WebKit's default location handling.
- **See:** [ADR 0094](../adr/0094-browser-tabs-for-local-web-servers.md).

### Browser tabs: logins and stored site data

- **Writes:** The plugin uses WebKit's default persistent store, separate from Safari. Tabs share each site's cookies, logins and storage. The probe observed WebKit blocked third-party cookies across sites.
- **Limits:** File previews share storage but neither send nor retain cookies.
  - In ⋯, Clear browsing data warns about signing out and asks for confirmation. `BrowserData` in `Browser.swift` clears `WKWebsiteDataStore.allWebsiteDataTypes` for every site and reloads the visible tab.
  - This clears cookies, local and session storage, IndexedDB, caches, service workers and file preview storage. Safari and the in-memory diagram store remain intact.
- **Not covered:** Nushi has no private window.
- **See:** [ADR 0094](../adr/0094-browser-tabs-for-local-web-servers.md), `Browser.swift`.

### Browser tabs: Save screenshot

- **Reads:** WebKit's `takeSnapshot` captures only the visible page area.
- **Writes:** Save screenshot writes a PNG only where you choose in the save panel.
- **See:** `Browser.swift`.

### Links clicked in a chat

A link from an agent or tool can select which browser profile and logins a page uses. The app checks for misleading link text before opening.

- **Runs:** Open local links in built-in browser defaults to on in Settings › General. Local HTTP and HTTPS links then use Nushi's browser store and logins.
  - Other sites and addresses with usernames use the default browser. Only HTTP and HTTPS reach browsers. `mailto:` uses the platform or phone page's mail handler.
- **Reads:** File links use only the chat preview through FindChatFiles and `WatchChatFile`. This includes absolute and relative paths and `~/` under the daemon's home.
  - `file:` accepts an empty host, `localhost` or `~`. Files can lie anywhere. Opening HTML runs the page under the preview rules below. Missing files produce a toast.
- **Limits:** Hover shows the full scheme, host and port. Only the path can shorten. Dart's `Uri` percent-escapes non-ASCII hosts to expose lookalikes.
  - The tooltip flags omitted usernames. For example, `https://bank.example@evil.example` shows evil.example.
  - Remote `file:` hosts and unsupported schemes such as `sandbox:`, `attachment:`, `javascript:` and app schemes trigger a toast without opening anything.
- **See:** [ADR 0094](../adr/0094-browser-tabs-for-local-web-servers.md), `app/lib/markdown/link_target.dart`.

### Page previews on the Mac

An agent's HTML, SVG or PDF runs in a WKWebView with its scripts and the network on, as a page opened in a browser would.

- **Runs:** the page's scripts, with the network on.
- **Reads:** files only inside the chat's folder or the worktree holding it. For a page outside them, its own folder when the chat's tool calls wrote it (`chatWrote`), else no file but itself (`pageRoot`).
  - Why: any file opens, a downloaded page too, and its folder may be your home folder. Such a page's own pictures and styles beside it don't load; the default browser shows them.
- **Limits:**
  - Only WebKit's free defaults hold, and the ones below.
  - No script message handlers. Nothing from the page reaches Nushi.
  - No cookies sent or kept. See the next entry.
  - The daemon's watch says the file is there: any regular file.
  - The web view then reads from disk itself.
  - A link inside the folder pointing out is loaded as its target, alone (`pagePlace`). One the page itself asks for is WebKit's to refuse: its sandbox follows the resolved path.
  - Its storage (`localStorage`, IndexedDB) is the `file:` origin's, apart from any site's.
  - Closed, a preview loads `about:blank`, so its page stops.
- **Not covered:**
  - Previews follow one rule: "we can trust what the agent writes and it's the user's responsibility".
  - So previews have no ADR, and hardening comes later.
- **See:** `Browser.swift`.

### Page previews: no cookies

Previews share WebKit's default data store with browser tabs. WebKit treats a `file:` page's frames and requests as first party, so without the rule a page could use a tab's logins.

- **Limits:**
  - A content rule list of `block-cookies` on the preview's web view (`PreviewCookies` in `Browser.swift`).
  - It is added before anything loads (`CookielessLoads`).
  - A preview whose rule can't be added loads nothing.
  - A load still waiting on the cookie rule never starts once the preview is closed.
  - Tested in a probe app (2026-11-06): a `file:` page's frame of a site another web view had signed in to got that site's cookie.
  - A frame of the same site inside another https site got none.
  - With the rule, the `file:` page's frame got none.
- **See:** `Browser.swift`.

### Page previews: leaving the page

A page could send itself, or open tabs, somewhere else. The main frame stays on its file; only a user's press lets one navigation out.

- **Limits:**
  - A navigation of the main frame away from the file opens in the default browser instead, under the rules below.
  - Only within a second of a press, or its release, in a web view.
  - Or of Return, Enter or Space pressed there: a click on a link, or a key that follows one.
  - A held key's repeats let none.
  - Each press lets one navigation out and no second. Typing in a page lets none.
  - Any other navigation is dropped. So a page that leaves on its own, by a script's `location` or a refresh, opens no tabs.
  - The window's event monitor sees these presses. Flutter doesn't, and the plugin doesn't give WebKit's navigation type.
  - Only http, https and file open, through the app that opens https. So a linked `.command` isn't run by Terminal.
  - mailto opens in Mail.
- **See:** `Browser.swift`.

### The show tool: opening a file

An agent can open a file in the preview with no click. So on the Mac a page runs on the harness's ask alone, or with none for Freehand, OpenCode and Deshi.

- **Reads:** nothing: it looks whether the file is there and of a type the preview shows as an artifact, wherever it is (`filewatch.Place`, `filewatch.Artifact`, `filewatch.Check`).
- **Limits:**
  - Only a regular file, links followed.
  - Its path is bounded: 4096 bytes, no NUL.
  - A refusal uses fixed text, because `tools.Service` logs a tool's error.
  - Its answer carries nothing of the file.
  - The path reaches the app in the `show` event and the row's input.
  - Both only ask `WatchChatFile`, which checks again.
  - The card and row mark control and bidi characters in the path.
- **Not covered:**
  - Nushi adds no allow rule and lists no annotations.
  - With Bypass permissions or "don't ask again", pages open unasked.
  - Freehand, OpenCode and Deshi never ask, so in their chats pages open unasked.
- **See:** [ADR 0068](../adr/0068-an-agent-opens-a-preview.md).

### The show tool: opening a local address (`url`)

The show tool takes a `url` in place of the path. An agent could aim it at another machine, so only this Mac's loopback is allowed.

- **Limits:**
  - http or https to this Mac's loopback only: localhost, `*.localhost`, 127.0.0.0/8, `[::1]`.
  - No user name, and no space, control character or backslash.
  - Its host is read as a browser reads it (`launchfile.LoopbackURL`), so no spelling reaches another machine.
  - The daemon sends the url as it read it (`show_url`).
  - The app opens it in a browser tab. The tab's rules apply as to a typed address.
- **See:** [ADR 0100](../adr/0100-agents-run-dev-servers-and-their-logs-show.md), [ADR 0068](../adr/0068-an-agent-opens-a-preview.md).

### Which call is a show call

The ask for a show call or a server's start names the file or the command. One not known for Nushi's own would ask without it.

- **Limits:**
  - Which call is a show call is read by the agent's harness, by its `ToolReader`.
  - A harness that reads no tool calls gets none of Nushi's tools, unless it calls them from code of its own (`MCPInCode`: Freehand's `bash` tool, opencode's Code Mode script), a call that is a plain command.
  - Deshi runs in the daemon and tells each call with its server and tool, so it needs no reader.
  - A test holds every other agent given them to reading its show calls (`knownagents`).
- **See:** [ADR 0068](../adr/0068-an-agent-opens-a-preview.md).

### Pages on Windows: the folder served as a site

A preview's folder is served as an ordinary https origin. The page's own script can read any file under it and, with the network, send it out.

- **Reads:** any file inside the preview's folder: the chat's, or the file's own when the chat wrote it. None outside. A page from elsewhere isn't served: it opens in the default browser.
- **Sends:** whatever the page's script sends. The page may use the network, as on the Mac.
- **Limits:**
  - The folder is a host of its own, `https://p<hash>.nushi.example/`.
  - That host reaches no network: `.example` is reserved.
  - The host is the first 64 bits of the folder's SHA-256. Pages of two folders don't share an origin.
  - A view moved to another folder stops serving the one before.
- **Not covered:** the page's script can read any file under its folder and send it out.
  - For example a `fetch` of `.env` or `.git/config`.
  - On the Mac the page is a `file:` page instead.
- **See:** [ADR 0134](../adr/0134-the-apps-capabilities-on-windows.md).

### Pages on Windows: WebView2 and its profile

A file's preview, a Mermaid file's diagram and the transcript's diagrams show in WebView2, hosted by the app's runner. A page carries none of a browser's sign-ins.

- **Writes:** the `pages` profile's data, beside Nushi's data folder, not in it: `%LOCALAPPDATA%\Nushi.WebView2`.
- **Limits:**
  - WebView2 is Edge's engine, the runtime Windows has.
  - Browser tabs aren't in it yet. They open in the default browser, as on Linux.
  - Each web view is in-private, in a profile of its own (`pages`).
  - Nothing a page stores outlives the web views.
  - The data sits outside Nushi's folder because Chromium gives its cache folders access entries of their own. The daemon refuses those in its folder.
  - A runtime that can't make an in-private web view (no `ICoreWebView2Environment10`) makes none. The page opens in the default browser instead.
  - The diagrams' page is the app's own `mermaid.html` and the pinned `mermaid.min.js`, served from its assets the same way.
  - Nothing else loads in the diagrams' page.
  - The build downloads WebView2's SDK from NuGet at a pinned version, checked against its SHA-256 before it's used.
- **Not covered:** cookies aren't blocked, unlike the Mac's preview. In-private only keeps them from being written to disk.
  - They are sent and kept for the `pages` profile, shared by every preview and diagram, while any web view is open.
- **See:** [ADR 0134](../adr/0134-the-apps-capabilities-on-windows.md).

### Pages on Windows: leaving the page

The main frame shows the file alone. A navigation the user started opens in the default browser; any other is cancelled.

- **Limits:**
  - Any navigation but the file is cancelled.
  - One the user started opens in the default browser, by WebView2's `IsUserInitiated`.
  - That is a link clicked, or the page's script within the few seconds a browser counts a click for.
  - Never one a page starts with no click.
  - It opens http and https.
  - A file under the folder opens as itself.
  - A `file:` address opens only for a file inside the folder.
  - Never one with a host or any other UNC path. Windows would open it over SMB and so send the user's NTLM credentials.
  - Mail opens with the mail app.
  - Downloads are cancelled.
  - Every permission is refused: camera, microphone, location, notifications.
  - No web message or host object reaches the app.
- **Not covered:** every navigation inside that activation window counts as the user's. So one click can let several out, as several browser tabs. The Mac lets one navigation out per press.
- **See:** [ADR 0134](../adr/0134-the-apps-capabilities-on-windows.md).

### Page previews on the phone

On the phone a page runs in a sandboxed frame with an origin of its own. It can't reach the app's storage or device key.

- **Runs:** the page's scripts, with the network, inside a frame of `frame.html`.
- **Limits:**
  - The relay serves `frame.html` sandboxed: `sandbox allow-scripts`. The iframe has the same sandbox.
  - So it has an origin of its own: no IndexedDB, no device key, no reach into the app.
  - It has a CSP of its own that lets scripts and the network run.
  - Only the app may frame it: `frame-ancestors 'self'`, `X-Frame-Options: SAMEORIGIN`.
  - The app's CSP has `frame-src 'self'`.
  - A `srcdoc` or `blob:` frame doesn't work: WebKit gives it the app's CSP, so no inline script runs.
  - The page can post messages to the app, which listens for none.
- **Not covered:**
  - The phone's previews follow the same rule as the Mac's: "we can trust what the agent writes and it's the user's responsibility".
  - So they have no ADR, and hardening comes later.
- **See:** [Page previews on the Mac](#page-previews-on-the-mac).

### Mermaid diagrams

An agent's diagram text runs through mermaid.js in a hidden web view. A hostile diagram could try to run links or script, or hold a core busy.

- **Runs:** mermaid.js at its strict level: labels as text, no clicks or links.
- **Limits:**
  - The web view loads only Nushi's page and the pinned script. Every other navigation is refused.
  - On the Mac one hidden WKWebView draws every transcript block, one at a time.
  - Each block gets 10 s at most. A slower one fails.
  - Its web view then goes, and its WebContent process is killed by WebKit's private `_webProcessIdentifier`.
  - So someone else's diagram can't hold the rest or keep a core busy.
  - On Windows one hidden WebView2 works the same way: 10 s each at most, every call into its page included.
  - A slower one fails. Its web view is closed and a new one made for the next, so it can't hold the rest.
  - On the phone diagrams use the sandboxed frame of the page previews.
  - The phone's script comes from the relay, with `Cross-Origin-Resource-Policy: cross-origin` for that one file.
  - A parse error's message is mermaid's, about the text. It is shown as text.
  - The diagrams' hidden web view (`Diagrams.swift`) has a store of its own, in memory.
  - A Mermaid file's preview (`WebKitDiagram`) sends and keeps no cookies, as a page's preview does.
  - Closed, it loads `about:blank`, so its page stops. The diagram's filter lets that through only then.
- **Not covered:**
  - A WebKit without `_webProcessIdentifier` leaves the process to run until mermaid's own limits end it.
  - On Windows the renderer process is WebView2's to end, not killed by Nushi.
  - So a busy core may stay busy until mermaid's own limits end it.
- **See:** [ADR 0057](../adr/0057-mermaid-diagrams.md), `Diagrams.swift`.

### Pages on Linux

The app has no web view on Linux. No page an agent wrote, and no site, runs inside Nushi.

- **Runs:** GIO's app for https, started by the runner (`nushi/browser`). Never `xdg-open`.
- **Limits:**
  - A page's preview and a browser tab are placeholders.
  - A page opens only on the user's click: the placeholder's button, Open in browser, the address bar's button or Return in it, a show row's Open, a chat's link.
  - Never on the agent's `show` or a dev server's start.
  - A preview opens only the path the daemon's watch confirmed.
  - The runner opens http, https and file only. So a file isn't run by the app for its type.
  - A chat's link goes that way too, http and https only, as everywhere.
  - A show row's Open takes the agent's own argument, not the daemon's checked address.
  - So it's there only for what a browser tab would show: http or https, no user name, as on the Mac.
- **Not covered:**
  - The page opens in the default browser, in the user's own profile with its cookies and logins, under that browser's rules.
  - The Mac's preview limits don't apply: no cookie rule, no read limit to the chat's folder for a `file:` page.
  - There is no block on the local network for a site's page.
- **See:** [ADR 0104](../adr/0104-the-app-runs-on-linux.md).

### Find in a page

⌘F in an HTML preview or a browser tab on the Mac runs Nushi's find script in the page's web view. A page can learn what was searched for on it.

- **Runs:** Nushi's find script in a content world of its own (`WKContentWorld.defaultClient`).
- **Reads:** the page's visible text.
- **Sends:** nothing anywhere. Nothing from the page reaches Nushi but the count and the current match's number.
- **Limits:**
  - The code is `PageFind` in `app/macos/Runner/PageFind.swift`, its script `PageFind.js`.
  - The query and the colours are passed as arguments, never pasted into the script.
  - The colours are checked to be `rgba()` before they go in its style sheet.
  - It marks matches with the CSS Custom Highlight API in an adopted style sheet.
  - It changes nothing in the page's DOM.
  - The page's own scripts can't see or change the script's variables.
  - Nothing the find does fires an event or changes the page's DOM or selection.
  - WebKit keeps a page's own view of the registry once the page has read it. A delete from Nushi's world doesn't reach it.
  - So the script empties every range before it takes the marks away, on a new query or Esc.
  - The page keeps empty ranges, not the last query.
  - WebKit's own find (`WKWebView.find`, and the private `_findString:options:maxCount:`) is not used, and is no more private.
  - It sets the page's selection to the match (`selectionchange`, `getSelection()`).
  - It reveals `hidden="until-found"` text (`beforematch`), and focuses or blurs the window.
- **Not covered:** **a page can learn what was searched for on it** while the marks show.
  - Its scripts can read `CSS.highlights`, under the names `nushi-find` and `nushi-find-now`, and their ranges.
  - So it learns each match's text as on the page, and which is current.
  - It can read the adopted style sheet, so the colours.
  - It sees the scroll that brings a match into view.
- **See:** [ADR 0143](../adr/0143-a-page-finds-with-a-script-of-its-own.md), `app/macos/Runner/PageFind.swift`.

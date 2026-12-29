# Nushi dependency tree

Arrows point from a consumer to what it uses. A box with several names groups
siblings. The same package can appear on several branches. See
[Dependencies](development.md#dependencies) for what each library does.

```mermaid
flowchart TD
    root[Nushi] --> dart[Flutter workspace] & go[Go module] & lint[Lint module]
    dart --> app["nushi<br/>Desktop and phone"]
    go --> daemon[nushid] & relay[nushi-relay] & tools[Build and test tools]
    lint --> checks["golangci-lint<br/>govulncheck"]
```

## Flutter app

The [app](../app/pubspec.yaml) depends on three workspace packages.
`daemon_transport` brings in the fourth, `noise`. Rounded boxes are packages
in this repository. This chart shows all direct dependencies of the app and
those four packages. It omits external packages’ own dependencies.

```mermaid
flowchart LR
    app(nushi) --> transport(daemon_transport) & find(find) & md(markdown_view)
    transport --> noise(noise) --> cryptography
    transport --> http2 & shared["connectrpc<br/>web"]
    find --> meta
    md --> markdown["flutter_markdown_plus<br/>markdown"] & flutter
    app --> shared & flutter
    app --> rpc["protobuf · fixnum<br/>crypto · qr"]
    app --> platform["dbus · desktop_drop<br/>file_selector · url_launcher<br/>flutter_web_plugins"]
    app --> preview["webview_flutter_platform_interface<br/>webview_flutter_wkwebview"]
    app --> editor["diff_view · sumi · xterm2<br/>re_editor · re_highlight"]
    app --> images["flutter_svg · path_parsing · xml"]
```

The workspace shares one [lockfile](../pubspec.lock). The app and packages
also use `very_good_analysis` and either `test` or `flutter_test`. App tests
add `async` and `integration_test`. Transport tests add `protobuf`.

## Go daemon and relay

The first arrows show which external modules Nushi code imports in
[nushid](../cmd/nushid) and [nushi-relay](../cmd/nushi-relay). The charts
combine macOS, Linux and Windows builds and shorten module paths.

The relay shares the daemon’s WebSocket library but does not import
Noise. The phone and daemon handle end-to-end encryption.

```mermaid
flowchart LR
    d[nushid] --> agents["acp-go · claude-acp-go<br/>codex-acp-go · deshi"]
    d --> rpc["connect · protobuf"]
    d --> data["toml · hujson · yaml/v3<br/>goldmark · x/image"]
    d --> platform["pty (Unix)<br/>dbus/v5 (Linux)"]
    d --> sqlite & noise[flynn/noise] & net[x/net] & ws[gorilla/websocket] & sys[x/sys]
    r[nushi-relay] --> ws & crypto[x/crypto]
    r -->|Windows| sys
    noise --> crypto
    ws --> net
    crypto -->|relay only| net
    net --> text[x/text]
```

Two branches account for most of the [Go module](../go.mod)’s indirect
dependencies. The chart below follows those branches and omits repeated
edges to `x/sys`.

```mermaid
flowchart LR
    deshi -->|Unix| mcp[modelcontextprotocol/go-sdk]
    mcp --> schema["jsonschema-go · uritemplate/v3"]
    mcp --> x["x/oauth2 · x/sync · x/time"]
    mcp --> encoding[segmentio/encoding] --> asm[segmentio/asm]
    sqlite --> libc
    libc --> mathutil --> bigfft
    libc --> memory
    libc --> other["go-humanize · uuid<br/>go-isatty · go-strftime"]
```

`tools/webbuild` imports `brotli` for compression. Neither binary imports it.
The protocol generators use the main module’s Connect and Protobuf versions.
The [lint module](../tools/lint/go.mod) resolves its dependencies separately.

## Check the current dependencies

Run these from the repository root. Pub shows the workspace tree, including
development dependencies. Go lists the external modules for the current
platform. Replace `./cmd/nushid` with `./cmd/nushi-relay` to check the relay.

```sh
flutter pub get --enforce-lockfile
flutter pub deps --style=tree
go list -deps -f '{{if .Module}}{{if not .Module.Main}}{{.Module.Path}}{{end}}{{end}}' ./cmd/nushid | sort -u
```

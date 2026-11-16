# 0162. The daemon's small capabilities on Windows

Status: accepted, 2026-12-08. Amends [0124](0124-the-daemon-builds-on-windows.md) (the daemon on Windows).

## Context
The daemon built and started on Windows (ADR 0124) with several capabilities off: the keychain answered `ErrUnsupported`, so GitHub's and Jira's pasted tokens couldn't be kept; nothing kept the machine awake, so a paired phone lost the daemon when Windows slept; the system's proxies were never read, so behind a corporate proxy GitHub, Jira and the relay couldn't be reached. Each has a Windows API of its own; none needs cgo, and `golang.org/x/sys/windows` wraps few of them, so the rest are lazy procs of the system's DLLs.

## Decision
- **The keychain** is Credential Manager: a generic credential named `<service>:<account>` (the Mac's item is found by both), its comment the label, `CRED_PERSIST_LOCAL_MACHINE` (kept across logons, never roamed), through advapi32's `CredWriteW` (which replaces in place), `CredReadW` and `CredDeleteW`, in the process's memory. It never prompts, so `Get`'s prompt changes nothing; `ERROR_NOT_FOUND` is `ErrNotFound`, a logon session without a store `ErrNoKeychain`. A secret over 2,560 bytes (`CRED_MAX_CREDENTIAL_BLOB_SIZE`) is refused before the call.
- **Keep-awake** is `SetThreadExecutionState(ES_CONTINUOUS | ES_SYSTEM_REQUIRED)`. The state belongs to the calling thread, so a goroutine locked to its own OS thread sets it and holds it until stop, then clears it; it ends with the daemon, as caffeinate's `-w` and Linux's tail do.
- **Proxies** are the environment's when it names one (as on the Mac, without ALL_PROXY), else the user's settings through WinHTTP (`WinHttpGetIEProxyConfigForCurrentUser`, the settings WinINet and Settings › Network › Proxy share). Auto-detect or a setup script goes to `WinHttpGetProxyForUrl` (auto-detect first when both are on, as Windows does), which fetches the PAC file directly and runs it in WinHTTP's service, asked only scheme://host:port/, with no automatic logon to the script's server. Its answer is what WinHTTP makes of the script's: the PROXY and HTTPS entries in order, a DIRECT after them dropped (so a proxy that's down isn't gone around, where the Mac's would go direct), and SOCKS and HTTP entries not read (an answer that starts with either comes back as no proxy, so direct). Auto-detect finding no script is no failure: the static list stands for 5 minutes, for every host (DHCP's and DNS's look isn't spent again on each new host); a setup script is still run. One WinHTTP session serves every lookup, so what WinHTTP learned of a PAC file carries to the next host. A loopback host (`localhost`, `127.0.0.0/8`, `::1`) goes direct unless the exceptions hold `<-loopback>`, as Windows does. A script that fails falls back to the static list for 30 seconds, as the Mac's PAC does. The static list takes the request's scheme's entry, else one for every scheme, else `socks=`'s, taken as SOCKS5 (WinINet speaks SOCKS4 to it, which Go hasn't got, so a SOCKS4-only server fails); its exceptions are `<local>` (a name without dots) and patterns.

## Consequences
- GitHub's and Jira's tokens survive a daemon restart on Windows, readable by any program of the user's (as on Linux) and listed by `cmdkey /list`.
- With "Automatically detect settings" on (Windows' default), a lookup asks WPAD (DHCP, then DNS; again at most every 5 minutes while none answers): whoever answers `wpad` on the network can name the proxy, as for every program on the machine; the daemon's traffic is TLS, so such a proxy sees hosts only.
- The tests of each run in CI's Windows job; the keychain's round trip with `NUSHI_KEYCHAIN_TEST=1`, in the runner's own Credential Manager.

## Alternatives considered
- Credential Manager through `cmdkey` or PowerShell: the token on a command line or through another process.
- `CRED_PERSIST_ENTERPRISE`: roams the token to other machines with the profile.
- `PowerSetRequest` for keep-awake: a handle the daemon holds rather than a thread, but it needs a reason string and a request object for what the thread's state already does.
- Parsing PAC files in Go (a JavaScript engine as a dependency), or leaving auto-detect out as the Mac does: WinHTTP runs both as the rest of Windows does.

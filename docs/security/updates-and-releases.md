# Updates, releases and signing

[Security notes](../security.md)

### Releases and the Homebrew tap

- **Limits:** Nushi signs the Mac app with [its own certificate](#the-release-signing-key). The app lacks Apple notarization.
- **Not covered:** The cask clears quarantine, bypassing Gatekeeper. Anyone who can publish an `afrase/nushi` release or push to `afrase/homebrew-tap` controls what `brew install` runs.
- **See:** [ADR 0055](../adr/0055-releases-and-the-homebrew-cask.md), `.github/workflows/release.yml`.

### The public site

- **Writes:** The copy button puts the displayed Homebrew command on the clipboard. It does not run it.
- **Sends:** The browser requests fonts from Google Fonts. Review comments in the sample diff stay in the page, even when you choose **Send to Claude**.
- **See:** `site/index.html`, `site/page.js`, `site/demo.js`.

### The release workflow

Publishing a release runs the tagged commit's `.github/workflows/release.yml`. The tag author controls job steps and permissions, including on a [beta branch](../adr/0108-beta-versions.md). A manual run from `main` uses that branch's workflow against the selected tag.

- **Runs:**
  - `tag` validates the version and resolves the commit. Releases and manual rebuilds do not read CI status or start tests. A publisher can ship a commit with missing or failing checks.
  - On a published release's first attempt, `reuse` looks for [an app CI built](#signing-an-app-ci-built). With one, `app` is skipped.
  - `app`, `linux`, `windows` and `relay` build the tagged code with `tools/release.sh`. `publish` attaches artifacts for both manual and published runs.
  - If GitHub finds no arm64 Mac for `app`, an Intel Mac [builds it instead](#building-on-an-intel-mac).
  - When you manually rebuild a tag that predates the Windows installer, the workflow rebuilds only the artifacts that tag supported.
  - If a checksum tool fails or returns an invalid SHA-256 digest, the build stops before upload.
  - Only release events run `draft`, `undraft` and `withdraw`. `draft` checks the latest release and newest beta before hiding the release during builds. It leaves existing public releases with files visible. If it fails, nothing is attached.
  - After cask generation, `undraft` republishes before the tap update. Its workflow token prevents another release run.
  - If a run ends before publication, `withdraw` hides a release only when `draft` did not and it is public without its app's zip. It never hides one that a run finished, including when jobs are run again.
  - `draft`, `undraft` and `withdraw` change nothing when GitHub's answer about the release is missing or incomplete.
  - `report` reads the public release and writes on the run's summary page whether it is out and whether anything is left to do.
- **Limits:** Tag resolution, builds and `report` use read-only tokens. Only `draft`, `publish`, `undraft` and `withdraw` have `contents: write`. They run workflow steps and pinned actions without a repository checkout.
- **See:** [ADR 0055](../adr/0055-releases-and-the-homebrew-cask.md), [ADR 0108](../adr/0108-beta-versions.md), `.github/workflows/release.yml`.

### Casks and the tap deploy key (`casks`, `tap`)

- **Runs:** The first `casks` step uses a read-only token to check the latest release and newest beta. The current release must qualify at `draft` and remain current.
  - `casks` retrieves the tag and runs `tools/cask.sh` without a token in its environment. The script selects casks, generates their text from `packaging/homebrew/nushi.rb` and uploads an artifact.
  - `tap` accepts only regular files for `nushi` and `nushi@beta` and pushes them to the tap.
- **Limits:** Only `tap` uses the `homebrew` environment. It permits release tags (`v*`) and manual runs from `main`. The checkout action uses `HOMEBREW_TAP_SSH_KEY` to fetch and push the tap over SSH. The job has no Nushi checkout or repository token permissions.
  - Separate jobs prevent code on a runner with sudo from surviving into a later step and reading its environment.
- **Not covered:** The tag still controls the cask text and the app. The SSH deploy key can write the whole tap, not just the two casks. Deshi’s release job shares the key. Revoking it stops both publishers.
- **See:** [ADR 0055](../adr/0055-releases-and-the-homebrew-cask.md), `.github/workflows/release.yml`, `tools/cask.sh`, `packaging/homebrew/nushi.rb`.

### Linux golden images

- **Runs:** The Linux x64 comparison job renders the views again on failure. Its repository token is read-only.
- **Writes:** CI uploads comparison failures and candidate images for seven days. It never accepts or commits images from a PR. Review them before updating the baselines.
- **See:** [Goldens and renders](../development.md#goldens-and-renders), `.github/workflows/ci.yml`.

### Mac CI

- **Runs:** `.github/workflows/mac.yml` calls CI’s Mac job nightly on `main` outside forks, or on a branch or tag selected by someone with write access. No pull request or push runs it.
- **Writes:** Nightly runs can save dependency caches for `main`. Manual runs only restore them.
  - A release's `app` and `intel` jobs can restore the Flutter SDK and `mermaid.min.js` from these caches. They save none. `tools/mermaid` checks its file against `mermaid.lock` again. Nothing checks the restored SDK.
  - Runs on `main` keep the ad hoc signed Mac app for seven days. They package it before lint and tests run. Other branches and tags keep none. A release can sign [the app kept from `main`](#signing-an-app-ci-built).
- **Limits:** The job has read-only repository access. It tests signing with a disposable certificate. It cannot use the release signing secrets.
- **See:** [ADR 0129](../adr/0129-ci-runs-goldens-alone-on-macos-and-skips-what-a-change-cant-touch.md), `.github/workflows/ci.yml`.

### The nightly stress workflow's issues (`stress.yml`)

- **Runs:** Every night, `.github/workflows/stress.yml` tests all Go packages. The `stress` job runs `make stress-all` on `main` with a read-only token, never on a fork.
- **Writes:** For up to ten failing tests per run, `issues` opens an issue or comments on the matching open title.
- **Limits:** Only `issues` has `issues: write`. It has no other permissions. It uses `gh`, `jq` and the report artifact without retrieving or running repository code.
  - Report text in titles allows only letters, digits, spaces and `_/.()-`. Bodies pass through a file, never the command line.
- **Not covered:** Issues reproduce raw test output.
- **See:** `.github/workflows/stress.yml`, `tools/stress`.

### The release signing key

The Mac app, its frameworks and the daemon helper share a self-signed certificate. Anyone with the key can sign software that macOS recognizes as Nushi.

- **Limits:** `tools/make-signing-cert.sh` creates a ten-year RSA 3072 certificate. These designated requirements stay constant across releases.

    ```
    identifier "com.nushihq.Nushi" and certificate leaf = H"<the certificate's SHA-1>"
    identifier "com.nushihq.Nushi.daemon" and certificate leaf = H"<the certificate's SHA-1>"
    ```

  - macOS uses these requirements to preserve Downloads, Documents, Desktop and App Management permissions across updates.
  - The creator keeps the `.p12` and password in a password manager outside GitHub. Repository secrets hold `NUSHI_SIGN_P12` (base64) and `NUSHI_SIGN_P12_PASSWORD`.
- **Not covered:** [A leaked key](#a-lost-or-leaked-signing-key) puts those permissions at risk.
- **See:** [ADR 0055](../adr/0055-releases-and-the-homebrew-cask.md)'s 2026-12-02 amendment, `tools/make-signing-cert.sh`.

### The `sign` job

Only the release `sign` job uses the signing key. Publishing a release here or requesting a manual run requires write access.

- **Runs:** `release.yml` passes the secrets to `.github/workflows/sign.yml`. A fresh GitHub-hosted Intel Mac handles signing without installing dependencies or compiling code.
  - The `app` or `intel` job, or CI's Mac job on `main`, builds Flutter, plugins, Go and dependencies without those secrets. It transfers only an ad hoc signed zip.
  - `tools/stamp-mac.sh` [checks and stamps CI's app](#stamping-cis-mac-package) before the key import. The job never runs the app.
  - A sparse checkout retrieves the tag's signing scripts and `packaging/signing-cert.sha256`.
  - `tools/sign-keychain.sh` imports the key into a dedicated keychain. `tools/sign-release.sh` signs the bundle. An `always()` step immediately locks and removes the keychain.
- **Limits:**
  - Only the import step receives secrets in its environment. Fork pull requests and CI receive none.
  - The keychain disallows key export. Its partition list is `apple-tool:` and its access list allows only codesign.
  - The runner lists the keychain only between import and removal because codesign needs a listed identity.
  - The signing step checks both identity hashes from the import step for 40 or 64 hexadecimal digits.
  - `security import` requires a password argument. The system's `/usr/bin/openssl` reads the original password from the environment and opens the `.p12`.
  - A pipe carries the key between openssl processes without writing plaintext to disk. Only a temporary password for the repackaged key appears in the process list.
  - CI tests signing with a disposable certificate on its build runner. Build processes can reach that test key.
- **Not covered:**
  - Only job processes run on the signing runner. A process under the same account could read the environment or access the keychain during signing.
  - Tag authors control scripts and workflow code that can use the key. A compromised build can supply a malicious zip for signing.
  - No protected GitHub Environment requires approval. A future `release-signing` environment could hold both secrets and require reviewers for each release.
  - That change would add `environment: release-signing` to the `sign.yml` job and exclude CI tests.
- **See:** [ADR 0055](../adr/0055-releases-and-the-homebrew-cask.md)'s 2026-12-02 amendment, `.github/workflows/sign.yml`, `tools/sign-keychain.sh`, `tools/sign-release.sh`.

### Signing an app CI built

A release can sign the Mac app that CI's Mac job packaged on `main`, so it needs no second build. The `reuse` job finds it.

- **Reads:** `tools/release-mac-package.sh` reads this repository's CI runs, their jobs and the `mac-app` artifact. It looks once and does not wait.
- **Runs:** The tag's script, with a token that has `actions: read` and `contents: read`. Nothing from the app runs.
- **Limits:** Only a passing run on `main` at the release's exact commit counts: **Mac CI**, nightly or started by hand. The script also accepts a push, which kept an app until 2026-12-30. PRs, forks and other branches never do.
  - The Flutter version and runner label must be the release's. The artifact must date from the step that keeps it and match GitHub's SHA-256 digest.
  - Without such an app, on any error, for older tags, manual rebuilds and **Re-run all jobs**, `app` builds from the tag.
- **Not covered:** CI's lint and tests run on the same runner after the upload. The time and digest checks catch a replaced artifact, not a compromised build.
  - If signing refuses CI's app, the release stays a draft. **Re-run failed jobs** takes the same app again. **Re-run all jobs** builds from the tag.
- **See:** [ADR 0055](../adr/0055-releases-and-the-homebrew-cask.md)'s 2026-12-30 amendments, `tools/release-mac-package.sh`, `.github/workflows/release.yml`.

### Building on an Intel Mac

When no arm64 Mac takes the `app` job, the `intel` job builds the same commit on a GitHub-hosted Intel Mac. `unassigned` decides that.

- **Reads:** GitHub's record of the run's attempt, its `app` job and that job's annotations.
- **Runs:** `unassigned` runs one step of the workflow with a token that has `actions: read` and `checks: read`. It has no checkout. `intel` runs the `app` job's own steps, with `contents: read` and no secrets. `sign` signs the result as it signs any other.
- **Limits:** All of this must hold, or nothing is built and the release stays a draft:
  - The run is a published release's and was not cancelled. `reuse` found no app.
  - One job has the `app` job's name in this run, attempt and commit, with its runner label. It ended as cancelled, had no runner and no steps, and began in this attempt. A re-run lists the jobs it keeps under its own number, with their old times.
  - GitHub's only failure annotation on it is `The job was not acquired by Runner of type hosted even after multiple attempts`.
  - A failed or timed-out build, a cancelled run and an incomplete answer never lead to an Intel build. Neither does a manual rebuild, whose tag can predate the Makefile's arm64 setting.
  - `make package` builds the daemon, the app and its frameworks for arm64 on any Mac. `tools/check-bundle.sh` refuses a package in which one of them is not arm64 alone, before the upload and again on the signing Mac.
- **Not covered:** As with `app`, no job runs the app it builds.
- **See:** [ADR 0055](../adr/0055-releases-and-the-homebrew-cask.md)'s 2026-12-31 amendment, `.github/workflows/release.yml`.

### Stamping CI's Mac package

`tools/stamp-mac.sh` gives an app that CI packaged as `0.0.0-ci` a release's version and build number. It can run on the signing Mac before the key is there.

- **Reads:** On a Mac, a daemon compiled as `0.0.0-ci` reads its version from its own helper's `Info.plist`. It finds the file from its executable's path, never the working folder or environment.
- **Writes:** The script replaces CI's zip and `.sha256` with the release's. If a check fails, it leaves them alone.
- **Runs:** macOS's own tools and Nushi's signing scripts, nothing from the zip. `tools/check-bundle.sh --mac` cannot choose the Linux or Windows checks, which run the package's daemon.
- **Limits:** The zip must match its `.sha256` and hold only `Nushi.app`, with no links beyond the frameworks' six. The app must pass `tools/check-bundle.sh`.
  - The daemon must be compiled as `0.0.0-ci` and name the release's commit in Go's build record.
  - The script checks the unpacked files, since `ditto` does not follow the zip's own list.
- **Not covered:** The commit in the daemon catches a mix-up, not a forged app. Whoever picks the zip must check where it came from.
- **See:** `tools/stamp-mac.sh`, `cmd/nushid/release_darwin.go`.

### What release signing proves and checks

A valid signature establishes continuity with earlier releases using the same key.

- **Limits:** With the secret present, `tools/check-bundle.sh` uses `NUSHI_SIGN_SHA256` to check every component before packaging and again after extracting the new zip. Any mismatch fails the release.
  - `codesign` signs and verifies every architecture. The certificate and requirement are read from the arm64 code, which users run. A manual rebuild of an older tag uses that tag's script, which reads the Intel code of a part that has both.
  - If `packaging/signing-cert.sha256` exists, the certificate must match it. A missing secret then fails the release.
  - With neither file nor secret, as in a fork, the app retains its ad hoc signature.
  - Casks use the final signed zip's `.sha256`. CI exercises the signing scripts with a disposable certificate.
- **Not covered:** A signature cannot establish code quality or Apple approval. Gatekeeper still distrusts the app. Signing omits timestamps because they require Apple's service.
- **See:** [ADR 0055](../adr/0055-releases-and-the-homebrew-cask.md)'s 2026-12-02 amendment, `tools/check-bundle.sh`, `packaging/signing-cert.sha256`.

### A lost or leaked signing key

A leaked key can give another program Nushi's privacy permissions.

- **Limits:** After loss or disclosure, replace the certificate and secrets. Commit the new fingerprint in `packaging/signing-cert.sha256` so reviewers can see the change.
  - The next release requests each permission again.
  - After disclosure, users can remove old grants with `tccutil reset All com.nushihq.Nushi.daemon`. Repeat for `com.nushihq.Nushi`.
- **Not covered:** Signing does not protect tokens. Processes running as you can already read them ([The keychain on the Mac](github-and-jira.md#the-keychain-on-the-mac)).
- **See:** [ADR 0055](../adr/0055-releases-and-the-homebrew-cask.md)'s 2026-12-02 amendment.

### The relay's self-update (`nushi-relay -update`)

Only an explicit `nushi-relay -update` replaces the root-owned binary. The serving relay never checks for updates. The documented setup includes no timer.

- **Runs:** The updater runs as root but never executes the download directly. The relay service runs under its restricted account.
  - After installation, `-restart-unit` invokes `systemctl restart <unit>` without a shell. A restart failure reports the installed update and exits 1.
  - Unit names allow letters, digits and `:_.@-` but cannot begin with `-`.
- **Sends:** The updater requests `https://api.github.com/repos/afrase/nushi/releases/latest`. It downloads `nushi-relay-X.Y.Z-linux-<arch>.tar.gz` and its `.sha256` from GitHub's `browser_download_url` for each exact name.
  - Requests use the environment proxy and `nushi-relay/<version>` User-Agent without tokens or cookies.
- **Writes:** The updater creates a sibling file with the original mode and, as root, owner. It renames the file over the old binary only after validation.
- **Limits:**
  - Only newer stable releases with a `vX.Y.Z` tag qualify. Drafts and prereleases fail.
  - HTTPS applies throughout, including up to five redirects. The total timeout is five minutes.
  - Limits are 1 MB for JSON, 512 bytes for the checksum and 256 MB for the archive.
  - The archive must match the SHA-256 and contain exactly one regular file named `nushi-relay`, at most 256 MB.
  - The header must identify a 64-bit ELF executable (`ET_EXEC` or `ET_DYN`) for this machine. Failed checks remove the temporary file and preserve the installed binary.
- **Not covered:** The updater trusts GitHub over TLS. The unsigned archive and checksum share a release, so the checksum checks transfer integrity only.
  - Whoever publishes releases on `afrase/nushi` controls the binary that runs as root on the next `sudo nushi-relay -update`.
  - Publishers can also change the phone app and access its key ([ADR 0054](../adr/0054-the-phone-is-a-web-app-with-web-push.md)).
- **See:** [ADR 0149](../adr/0149-the-relay-updates-itself-when-asked.md), [ADR 0054](../adr/0054-the-phone-is-a-web-app-with-web-push.md).

### Update through Homebrew (`InstallUpdate`)

The Mac app sends an empty `InstallUpdate` request when you select Update or Retry.

- **Runs:** The daemon selects the installed cask and prefix from `/opt/homebrew/Caskroom` or `/usr/local/Caskroom`.
  - It runs `<prefix>/bin/brew update`, then `<prefix>/bin/brew upgrade --cask nushi@beta` or the same command for `nushi`. An update failure alone does not prevent the upgrade.
  - Homebrew runs directly as a child in its own session. It inherits the login shell environment, including proxy and Homebrew settings.
  - `NONINTERACTIVE=1`, `HOMEBREW_NO_ASK=1` and the absence of a terminal prevent password prompts.
- **Writes:** On failure, the final 4 KB of 64 KB retained output goes to `nushid.log`. The card shows one line.
- **Limits:** Only the local socket accepts `InstallUpdate` (`macOnly`). The daemon executable must reside under `/Applications/Nushi.app` or `~/Applications/Nushi.app`. Development daemons cannot upgrade the installed app.
  - Homebrew runs one job at a time for up to 15 minutes. No network data enters the command line.
  - The GitHub version appears on the card and prevents `nushi` from installing a prerelease. In that case `UpdateCheck.cask` stays empty (ADR 0109, 2026-11-24 amendment).
  - After installation the daemon checks `Caskroom/<cask>/<version>` once. Versions permit only letters, digits, `.`, `-` and `+` to prevent path traversal.
- **Not covered:** A paired device can still run commands in a terminal. The button adds no checks beyond `brew upgrade`. [Tap writers and release publishers](#releases-and-the-homebrew-tap) control the result.
  - macOS may ask Nushi Daemon for App Management or Automation access to control Nushi. Neither blocked the one observed update.
- **See:** [ADR 0109](../adr/0109-update-runs-homebrew.md).

### The update check

- **Sends:** Every 2 hours and on Check for updates, the daemon requests the latest `afrase/nushi` release from `api.github.com` through the system proxy.
  - Manual checks omit the previous ETag and add `_=<ns>` to avoid cached results.
  - GitHub sees the source address. Requests carry no token or user headers.
  - Beta checks request the ten newest releases, including prereleases.
- **Reads:** Beta versions follow the beta channel. Other versions check only for the existence of `/opt/homebrew/Caskroom/nushi@beta` or `/usr/local/Caskroom/nushi@beta`. Either directory enables beta checks.
- **Limits:** The tag must parse as a version. The app constructs the link from the tag and opens it only through `webLink` (HTTP or HTTPS).
- **See:** [ADR 0061](../adr/0061-the-daemon-checks-for-a-newer-release.md), [ADR 0108](../adr/0108-beta-versions.md).

### The update check's second host (`github.com`)

Unauthenticated GitHub API requests share a limit of 60 per hour per address. An office or VPN can share that address.

- **Sends:** Only an explicit rate limit response (403 or 429) from `api.github.com` triggers a request to `github.com` through the system proxy.
  - Stable checks request `/afrase/nushi/releases/latest` and beta checks request `/afrase/nushi/releases.atom`.
  - Requests omit tokens, cookies and user headers. The daemon discards response cookies.
- **Limits:**
  - The daemon reads the stable tag from the redirect's `Location` without following it.
  - Only `https://github.com/afrase/nushi/releases/tag/<tag>` qualifies as a redirect or feed link. Scheme, host and repository must match exactly. Usernames fail validation.
  - Tags must pass the API version check and contain at most 128 characters without slashes or control characters.
  - The XML reader accepts at most 4 MB and ten entries. It rejects declared and external entities.
- **Not covered:** The feed can include unpublished release tags. Beta users may see an update minutes before Homebrew offers it.
- **See:** [ADR 0061](../adr/0061-the-daemon-checks-for-a-newer-release.md), [ADR 0108](../adr/0108-beta-versions.md).

### The Linux tarballs

- **Writes:** `install.sh` runs as the current user without root. It installs the package in `~/.local/opt/nushi` and writes the `.desktop` file and icons under `$XDG_DATA_HOME`.
  - An absolute data path can point outside the home folder. Otherwise the script uses `~/.local/share`.
- **Limits:** Linux build jobs use read-only tokens.
- **Not covered:** The archives lack signatures. Each `.sha256` comes from the same release and checks only download integrity.
- **See:** [ADR 0104](../adr/0104-the-app-runs-on-linux.md).

### The Windows installer

The installer runs as you and never asks for admin rights. Inno Setup builds it in the release's `windows` job.

- **Writes:** The app and daemon go to `%LOCALAPPDATA%\Programs\Nushi`. Setup rejects other destinations and nonempty folders without a matching uninstall entry. An upgrade replaces packaged files and leaves unrelated files intact.
  - The Start menu shortcut is `%APPDATA%\Microsoft\Windows\Start Menu\Programs\Nushi.lnk`. It carries the AppUserModelID `com.nushihq.Nushi` and starts in your home folder.
  - Apps lists the uninstaller through `HKCU\Software\Microsoft\Windows\CurrentVersion\Uninstall\{218123F6-E223-4E43-B3EB-4559E4600DA6}_is1`.
- **Runs:** Before it changes files, the installer runs its own `nushid.exe` from its temporary folder as [`-stop-for-setup`](linux-and-windows.md#the-installers-stop-nushid--stop-for-setup). The uninstaller runs the installed one, only after you confirm the uninstall and before it removes any file.
  - The last page's Launch Nushi opens the shortcut. It's ticked by default and skipped in a silent run.
- **Limits:** The uninstaller removes what the installer wrote and what the app writes that names the install. The data folder `%LOCALAPPDATA%\Nushi` and the assistant's home `%USERPROFILE%\.nushi\assistant` stay.
  - While Nushi is open or the stop helper cannot run, the installer and uninstaller change nothing. A silent run waits on the Retry box unless it has `/SUPPRESSMSGBOXES`, which fails it at once.
  - The uninstaller deletes Start at login's `Nushi daemon` value under `HKCU\Software\Microsoft\Windows\CurrentVersion\Run` only when it starts this install's `nushi.exe` with exactly `-login`, along with its `StartupApproved` record.
  - It deletes `HKCU\Software\Classes\AppUserModelId\com.nushihq.Nushi`, the app's registration for notifications, only when the icon and activation command both point to this install.
  - It deletes `HKCU\Software\Classes\CLSID\{6E2A7C14-9B3D-4F58-A1E0-5C8D2B7F4A93}`, the COM server a click on a notification starts, only when its `LocalServer32` is this install's `nushi.exe`.
  - Nothing goes under `HKLM` or Program Files. The build job has a read-only token.
- **Not covered:** The installer lacks a signature, so SmartScreen warns. Its `.sha256` comes from the same release and checks only download integrity.
  - Any program of yours can change the installed files, as with the Linux tarball.
- **See:** [ADR 0177](../adr/0177-the-windows-installer.md), `app/windows/packaging/nushi.iss`, `tools/package-windows.sh`.

### A daemon whose executable is gone

- **Limits:** The daemon stops if two checks 30 s apart both find its executable missing.
- **See:** `cmd/nushid/deleted.go`.

### Known advisory: GO-2026-5932

The recorded govulncheck result for GO-2026-5932 had no fix. It concerned the unmaintained `golang.org/x/crypto/openpgp` package.

- **Limits:** Nushi requires x/crypto for autocert and Noise but never imports `openpgp`. The finding applied only at module level, so `make lint` passed.
- **Not covered:** The report can persist until x/crypto removes the package.

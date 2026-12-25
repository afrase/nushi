# Linux and Windows

[Security notes](../security.md)

Nushi ships the Linux app and daemon. The [Windows daemon](../adr/0124-the-daemon-builds-on-windows.md) builds, but neither it nor the [Windows app](../adr/0125-the-app-runs-on-windows.md) ships yet.

## Linux

### The app's name on D-Bus

- **Runs:** GApplication claims `com.nushihq.Nushi` on your session bus for a single app instance. Setting `NUSHI_DATA` disables that claim.
- **Limits:** Another instance or any process of yours on the bus can bring the window forward. Activation exposes no actions and opens no files.
- **See:** [ADR 0104](../adr/0104-the-app-runs-on-linux.md).

### Opening addresses on Linux (`nushi/browser`, `openMail`)

- **Runs:** The runner uses GIO defaults. It avoids `xdg-open` and the `gio` command because either may be missing or open on another machine in a VM.
- **Limits:** `nushi/browser` accepts HTTP, HTTPS and file addresses. It uses the HTTPS handler even for files so file associations cannot execute them.
  - If that handler is missing or fails, the runner reports an error without trying another app.
  - `openMail` accepts only `mailto:` and uses the default `mailto:` handler.
- **See:** [ADR 0104](../adr/0104-the-app-runs-on-linux.md), `app/linux/runner`.

### Links the Linux app opens

- **Runs:** Jira, GitHub, agent and account links and Ctrl-clicked terminal links use the [runner](#opening-addresses-on-linux-nushibrowser-openmail). HTTP and HTTPS go to the browser and mailto links to the mail app.
- **Limits:** These links bypass url_launcher and `xdg-open`.
- **See:** [ADR 0104](../adr/0104-the-app-runs-on-linux.md).

### Show in Folder, Open folder and Open as text on Linux

- **Sends:** Show in Folder sends a file URI to the owner of `org.freedesktop.FileManager1` on the [notification session bus](#notifications-on-linux).
  - If no owner exists, it opens the containing folder. Like Open folder, this passes the path to the default folder handler.
  - Open as text sends an absolute path to the `text/plain` handler regardless of file type.
- **Not covered:** Any process running as you can claim `org.freedesktop.FileManager1` and learn the path.
- **See:** [ADR 0104](../adr/0104-the-app-runs-on-linux.md), `app/linux/runner`.

### Notifications on Linux

- **Sends:** The app contacts `org.freedesktop.Notifications` (GNOME Shell, KDE, dunst or mako) through `DBUS_SESSION_BUS_ADDRESS` or `$XDG_RUNTIME_DIR/bus`. It never starts a bus.
  - As on Mac, the summary names the agent and event. The service escapes this plain text. The body contains the chat title and any turn failure reason.
  - The badge broadcasts only the number of chats needing attention via `com.canonical.Unity.LauncherEntry.Update` for `com.nushihq.Nushi.desktop`.
- **Limits:** For `body-markup` services, the app escapes `&`, `<` and `>` so agent text cannot add styles, links or images.
  - If the first bus ping fails, the app sends nothing for that run.
  - Only the service's `ActionInvoked` for a notification Nushi posted can open its chat. The click's activation token raises the window.
- **Not covered:** The service and processes monitoring the bus (`dbus-monitor`) can see notification text. Histories such as dunst's and GNOME's can retain it until dismissal.
- **See:** [ADR 0104](../adr/0104-the-app-runs-on-linux.md).

### Pasting in the composer on Linux

- **Reads:** Ctrl+V requests local `file://` URIs from the clipboard owner without blocking the window. It ignores web links, remote files and invalid UTF-8 names.
  - Without clipboard text, the app requests a picture.
- **Limits:** The app checks the PNG signature before accepting unchanged bytes. For other formats gdk-pixbuf decodes the image and converts it to PNG.
- **See:** [ADR 0104](../adr/0104-the-app-runs-on-linux.md), `app/linux/runner`.

### Apps the Linux runner starts

- **Runs:** External apps inherit the app environment without `NUSHI_*` or `NUSHID_*` variables. Mac `Launch Services` also excludes these variables.
- **Limits:** This prevents an editor or file manager from passing development data paths to later terminal sessions.
- **See:** [ADR 0104](../adr/0104-the-app-runs-on-linux.md), `app/linux/runner`.

### How the Linux app starts and stops the daemon

- **Writes:** The app shares the daemon data folder for `app.json`, `app.log` and `themes/`. It uses `NUSHI_DATA`, `$XDG_DATA_HOME/nushi` or the fallback `~/.local/share/nushi`.
- **Runs:** If no daemon answers, the app starts its package's `lib/nushid -login` in a detached session without systemd.
  - The daemon inherits graphical session and SSH agent settings. The app strips `NUSHI_*` and `NUSHID_*` variables, then adds `NUSHID_DATA` and, during development, `NUSHI_DATA`.
- **Limits:** `-login` marks descriptors above stderr close-on-exec. The daemon holds them unused until exit. Agents and terminals inherit none.
  - Restart uses `SO_PEERCRED` on this folder's `nushid.sock` to identify the listener. The app sends SIGTERM only if `/proc/<pid>/comm` reports `nushid`.
  - The daemon stops if two checks 30 s apart find the package's `lib/nushid` missing from the installation under `nushi`. `nushid` rejects unknown arguments.
- **See:** [ADR 0104](../adr/0104-the-app-runs-on-linux.md).

### Start at login on Linux

- **Writes:** Start at login creates `$XDG_CONFIG_HOME/autostart/com.nushihq.Nushi.daemon.desktop` (0600). The desktop session runs the package's nushid through `Exec` with desktop entry quoting.
  - The app creates or removes the entry at startup and when `startup.startAtLogin` changes. As on Mac, a manual addition or removal since the last check updates the setting.
- **Not covered:** Other programs running as you can write the same entry.
- **See:** [ADR 0104](../adr/0104-the-app-runs-on-linux.md).

### The daemon's data folder on Linux

- **Writes:** The daemon creates the data folder with mode 0700. An absolute `XDG_DATA_HOME` selects `$XDG_DATA_HOME/nushi`. Otherwise it uses `~/.local/share/nushi`.
- **Limits:** The daemon reads and clears the `NUSHID_DATA` from the launcher before loading the login shell environment. A profile change to `XDG_DATA_HOME` cannot redirect it.
  - Agents and terminals inherit no `NUSHI_*` or `NUSHID_*` variables. Development runs must supply their own data path.
  - Changing `XDG_DATA_HOME` leaves the assistant's home at `~/.nushi/assistant`. When two default data folders share it, `~/.nushi/assistant.lock` keeps the second assistant in its old home or paused.
- **See:** [ADR 0101](../adr/0101-the-daemon-runs-on-linux.md), [ADR 0168](../adr/0168-the-assistant-one-endless-chat.md)'s amendment of 2026-12-14.

### The login shell on Linux

Agents inherit the login shell environment, including secrets.

- **Reads:** The daemon checks your passwd shell through NSS with `getent passwd <uid>`, then `/etc/passwd`. Fallbacks are `$SHELL` and `/bin/sh` because Linux often lacks zsh.
- **Runs:** Before the socket answers, `getent` has 5 seconds. `procgroup.Bound` stops its children too. Mac uses the same limit for `/usr/bin/id -P`.
- **Limits:** Nushi discards even partial output on timeout or failure. It also uses `/bin/sh` when the chosen shell's `-c` syntax cannot run the login command.
- **See:** [ADR 0101](../adr/0101-the-daemon-runs-on-linux.md).

### Proxies on Linux

- **Reads:** Only environment settings apply. Login shell values override the daemon's initial environment as they do for agents.
- **Limits:** Each scheme uses HTTPS_PROXY or HTTP_PROXY, then ALL_PROXY if absent, with NO_PROXY exceptions. The daemon ignores gsettings and PAC files.
  - The relay connection accepts HTTP, socks5 and socks5h proxies. It rejects HTTPS proxies.
- **See:** [ADR 0101](../adr/0101-the-daemon-runs-on-linux.md).

### Keeping the machine awake on Linux

- **Runs:** While remote access is on, the daemon uses `PATH` to find `systemd-inhibit --what=idle:sleep --mode=block tail --pid=<its pid> -f /dev/null`.
- **Limits:** Both locks end with the daemon. The sleep lock prevents GNOME idle suspend because gsd-power ignores idle locks.
- **Not covered:** Closing the lid still suspends. Manual suspend may ask for an override. Without systemd or with a logind refusal, the daemon logs a warning and sleep remains possible.
- **See:** [ADR 0101](../adr/0101-the-daemon-runs-on-linux.md).

### Processes on Linux (`/proc`)

Linux exposes kernel process data through `/proc` where Mac uses sysctl. The daemon saves none of these readings.

- **Reads:** Process `stat` supplies parent, group, controlling terminal and start time. `/proc/stat` supplies boot time. These identify agent descendants, leftover server processes and terminal processes at hangup.
  - The daemon reads `cmdline` for agent descendants and foreground terminal programs without logging it.
  - The memory widget reads `smaps_rollup` for your processes only. The kernel restricts other users' data. Before kernel 4.14, Nushi uses the publicly readable `status` instead.
- **See:** [ADR 0101](../adr/0101-the-daemon-runs-on-linux.md), `internal/procfs`.

### Sessions open elsewhere on Linux

- **Reads:** To detect Claude sessions open elsewhere, the daemon compares the recorded `procStart` and `pidDomain` with the process start time from `stat`, `/etc/machine-id` and `/proc/self/ns/pid`.
- **Writes:** Nushi stores none of these readings.
- **See:** [ADR 0101](../adr/0101-the-daemon-runs-on-linux.md), [docs/facts/claude.md](../facts/claude.md), `internal/procfs`.

### Spell check on Linux

- **Runs:** The app loads enchant (`libenchant-2.so.2`) from the system library path and runs its providers in-process.
- **Reads:** Providers read your dictionaries. Checked words stay in the process.
- **Writes:** Opening a dictionary at startup creates an empty `$XDG_CONFIG_HOME/enchant/` folder (0700) if missing. `$XDG_CONFIG_HOME` defaults to `~/.config`.
  - Learn Spelling adds words to `<language>.dic` there. Other enchant apps share this list. Ignore lasts only in session memory.
- **See:** [ADR 0104](../adr/0104-the-app-runs-on-linux.md).

### Font lists on Linux

- **Runs:** Settings › Terminal and Settings › Appearance use only these fontconfig commands from the app's `PATH`. The first lists monospaced families and the second lists all families.

  ```
  fc-list :spacing=mono family
  fc-list : family
  ```

- **See:** [ADR 0104](../adr/0104-the-app-runs-on-linux.md), [ADR 0114](../adr/0114-app-and-code-fonts.md).

## Windows

### The daemon's data folder and its DACL (`ownDataFolder`)

Windows has no mode bits for the 0700 the Mac sets. So at each start the daemon gives the folder a protected DACL.

- **Writes:** the data folder: `%LOCALAPPDATA%\Nushi`, else under the home's `AppData\Local`, or `NUSHI_DATA`.
  - Its DACL gives full access to you and SYSTEM.
  - Nothing is inherited from the folder above.
  - The files in it inherit it, the token's and the socket's included.
- **Limits:**
  - Without this, a `NUSHI_DATA` such as `C:\nd` would inherit Authenticated Users' Modify.
  - Then any account could read or plant the token and so reach the socket.
  - The daemon refuses to start when the folder is a link or junction.
  - It refuses when the folder belongs to another account. An elevated administrator's Administrators counts as yours.
  - It refuses when the folder's security names no owner, as on a volume without access lists, since whose it is can't be told. So does an entry's check below.
  - It refuses when the DACL can't be set.
  - The link check is on the folder opened as itself.
  - That handle stays open, not shared for delete, until its DACL is set. So the folder can't be swapped in between.
  - A junction's DACL would land on its target. Whoever made the junction could point it elsewhere.
- **See:** [ADR 0124](../adr/0124-the-daemon-builds-on-windows.md).

### Entries planted in the Windows data folder

What another account put in the folder while it was open would stay that account's. A planted `agents` folder would run its code as you. A planted `nushid.sock` would get the app's token.

- **Reads:** every entry in the folder, once the DACL is set, when the folder wasn't already yours alone.
- **Limits:**
  - An entry's owner can always change its DACL.
  - The folder's DACL reaches neither an entry's own ACEs nor one whose DACL is protected. Hence the check.
  - Links and junctions are checked as themselves.
  - The daemon won't start, and names the entry, while one belongs to another account.
  - Or while one has a protected DACL.
  - Or while one has an ACE letting in anyone but you and SYSTEM.
  - Remove the entry and the daemon starts.
- **Writes:** `entries-checked` in the folder, after a clean check.
  - A folder already yours alone with that file in it isn't walked again.
  - No other account could have added anything since.
- **See:** [ADR 0124](../adr/0124-the-daemon-builds-on-windows.md).

### The assistant's home on Windows (`%USERPROFILE%\.nushi`)

The assistant's home is `%USERPROFILE%\.nushi\assistant`, beside the agents' own dot folders there, not under `%LOCALAPPDATA%` with the data folder.

- **Writes:** `%USERPROFILE%\.nushi`, given the data folder's DACL and checks (`ownDataFolder`): you and SYSTEM only, nothing inherited, `entries-checked` in it after a clean check.
- **Limits:**
  - A `.nushi` that is a link or junction, or another account's, is refused: the home stays where it was, and the chat says why.
  - A rename that fails because a program holds a file open (an antivirus, the indexer) is tried three times over about a second, then left for the next start.
  - No link is left at the old place: beta 2 never ran on Windows.
- **Not covered:** a roaming profile carries `.nushi`, and the home with it, to other machines; the data folder doesn't roam. Untested, as the rest of the port.
- **See:** [ADR 0168](../adr/0168-the-assistant-one-endless-chat.md)'s amendment of 2026-12-14, `internal/features/assistant/where_windows.go`, `cmd/nushid/dataaccess_windows.go`.

### Windows Terminal fragments under `%ProgramData%` (`readMachineFragment`)

A terminal's program can come from a fragment under `%ProgramData%`. Any account may add a file there: Users may create files and folders in `C:\ProgramData`. Windows Terminal itself checks none.

- **Reads:** a fragment under `%ProgramData%` only when all of the checks below hold.
  - Every check is read from handles Nushi holds until the file is read.
- **Limits, on each folder:** `%ProgramData%` and each folder below it down to the fragment's: `Microsoft`, `Windows Terminal`, `Fragments`, its source's.
  - It is a real folder, not a link or junction.
  - It is opened as itself and not shared for delete. So none can be renamed or swapped meanwhile.
  - It is owned by SYSTEM, Administrators or TrustedInstaller.
  - Not by you: a file of yours there proves nothing about who else could have written its folder.
  - On a folder below `%ProgramData%`, no ACE lets anyone else add a file or folder, write, delete, rename or re-own what's in it, or change its access.
  - On `%ProgramData%` itself only the deleting, renaming and changing count.
  - Adding to `%ProgramData%` can't touch a folder already there.
- **Limits, on the file:**
  - It is opened once, not followed if it's a link.
  - On that handle it has one hard link only. A second could be another account's link to some other administrator's file.
  - Its owner is one of the three.
  - No ACE lets anyone else write, delete, re-own or change it.
  - Its resolved path (`GetFinalPathNameByHandle`) is the one looked for under `%ProgramData%`'s own.
- **Limits, on ACLs:** an ACE of a kind Nushi doesn't read counts as letting anyone in. So does a NULL DACL.
- **Not covered:**
  - Whether installers' fragments pass depends on the folders' ACLs on a real machine. That is unverified so far.
  - One under a folder that lets Users create files is refused.
- **See:** [ADR 0132](../adr/0132-terminals-on-windows-run-on-conpty.md).

### Terminals on Windows (ConPTY)

A terminal runs as you on a ConPTY pseudo-console. Its program is the one Windows Terminal's default profile opens.

- **Runs:** the program on a ConPTY pseudo-console, as you.
  - It gets the agents' environment, the registry's, not the daemon's.
- **Reads:** for each new terminal, Windows Terminal's `settings.json`: the installed app's, its preview's or an unpackaged one's.
  - Also the fragments other apps put in `Microsoft\Windows Terminal\Fragments`.
  - Fragments are regular files only, 4 MiB each at most.
  - Yours under `%LOCALAPPDATA%` are read first, then everyone's under `%ProgramData%`. That is the order Windows Terminal reads them in.
  - The first that names the profile wins.
  - A command line in the profile's own entry in `settings.json` is above both.
- **Limits:**
  - A fragment that fails is logged and skipped.
  - The profile then falls back as if it had none: PowerShell 7, else Windows PowerShell.
  - Closing the terminal closes its pseudo-console, which ends what is attached to it.
  - It kills the program should it outlast a grace.
  - The daemon turns Ctrl+C on in itself, under a lock, for that start alone.
  - So the program takes Ctrl+C while the daemon still ignores it.
- **Not covered:**
  - Whatever can write those files chooses your shell, as it chooses Windows Terminal's.
  - What left the console, a window of its own or a detached program, lives on, as on Unix.
- **See:** [ADR 0132](../adr/0132-terminals-on-windows-run-on-conpty.md).

### A terminal's command line on Windows

The command line a profile names isn't run as written. Nushi parses and rebuilds it.

- **Runs:** the profile's command line, after these steps:
  - Its `%NAME%`s are expanded from the daemon's own environment, not the terminal's.
  - It is split into arguments by the C runtime's rules (`DecomposeCommandLine`).
  - Its program is found on the terminal's Path.
  - It is started on a line joined again with Go's quoting (`ComposeCommandLine`).
  - It goes through `batchfile` as any other command does.
- **Not covered:**
  - A program that reads its own command line by other rules may be given a line that means something else than Windows Terminal would give it.
  - For example cmd.exe's `/c` with quotes inside quotes.
  - Windows Terminal passes the line on whole.
- **See:** [ADR 0132](../adr/0132-terminals-on-windows-run-on-conpty.md).

### Batch files on Windows (`batchfile`)

cmd.exe reads a batch file's command line again by rules of its own. A `"`, `&` or `%` in an argument would end it, start another command or expand a variable.

- **Runs:** no batch file (`.cmd`, `.bat`) with Go's quoting. This holds for:
  - every command through `procgroup.Own`
  - every agent through `agentproc.Start`
  - each claude Claude's agent starts
- **Limits:**
  - An npm shim is one where each line that passes on `%*` runs node on one script under the shim's folder.
  - It runs as `node.exe` and that script, with no cmd.exe.
  - That `node.exe` is the one beside the shim, else the first in an absolute Path folder.
  - A pnpm shim's `NODE_PATH` is set too: its folders as the shim names them, before any already set.
  - Any other batch file runs only when its path and every argument have none of `"%!^&|<>()` and no control character.
  - Otherwise it is refused, saying why.
- **See:** [ADR 0126](../adr/0126-agents-on-windows-start-with-the-registrys-environment.md).

### No programs from the current folder (`NoDefaultCurrentDirectoryInExePath`)

Windows can run a program by a bare name from the current folder. For an agent that folder is a chat's project.

- **Writes:** `NoDefaultCurrentDirectoryInExePath=1` in the daemon's own environment, first thing.
- **Limits:**
  - Every command and agent it starts gets it (`batchfile.Environ`).
  - So neither CreateProcess nor cmd.exe runs a program by a bare name from the current folder.
- **See:** [ADR 0126](../adr/0126-agents-on-windows-start-with-the-registrys-environment.md).

### Agents' environment on Windows

Agents start with the registry's environment, as they start with the login shell's on Unix.

- **Reads:** the system's and your `Environment` keys, with query rights only.
- **Limits:**
  - Their values are kept in memory and never logged, as the login shell's are on Unix.
  - An agent's program is found on that Path with `PATHEXT`'s extensions.
  - It is never found in a folder that isn't absolute.
- **See:** [ADR 0126](../adr/0126-agents-on-windows-start-with-the-registrys-environment.md).

### Commands bound to a job object

The daemon puts itself in a job object so a cancel can end what a command started. Tracking is best-effort.

- **Runs:** at the first command bound to its context (`procgroup.Bound`), the daemon puts itself in a job object.
  - The job's one limit is `JOB_OBJECT_LIMIT_BREAKAWAY_OK`.
  - It lets a process started with `CREATE_BREAKAWAY_FROM_JOB` leave the job.
  - Without it such a start would fail with access denied.
  - The job limits nothing else. Every process the daemon starts is in it.
- **Reads:** the job's completion port, which tells it of each process created below it and each exit.
  - It opens each new one with `SYNCHRONIZE`, `PROCESS_TERMINATE` and `PROCESS_QUERY_LIMITED_INFORMATION`.
  - It holds that handle while the process lives, so its pid can't name another process.
  - It reads its parent's pid and its start, and groups it with its parent.
  - Each child of the daemon starts a group.
- **Limits:**
  - A cancel ends the command's group: what it started, even a process whose parent ended first.
  - It also ends what the port tells of after.
  - On Unix, a helper meant to outlive the command leaves its group with `setsid`.
  - Here a cancel also ends such a helper, unless it was started with `CREATE_BREAKAWAY_FROM_JOB`.
  - Nothing is killed by the command's exit or the daemon's, as on Unix.
  - A lost exit is caught by a check of the held handles at each exit and kill.
  - That check closes the handles of processes that have exited.
- **Not covered:**
  - The job's messages aren't guaranteed to arrive.
  - A process whose new-process message is lost, and what it starts, isn't tracked or killed by a cancel.
  - A process that asks to break away leaves the job. It is then neither tracked nor killed by a cancel.
- **See:** [ADR 0133](../adr/0133-windows-reads-listeners-and-memory-and-binds-commands-to-a-job.md).

### A cancel without a job

When the system refused the job object, a cancel ends the command's process tree with taskkill.

- **Runs:** `taskkill /T /F /PID <pid>`, as `%SystemRoot%\System32\taskkill.exe` by its full path, never one from `PATH`.
- **Limits:**
  - It ends that process and every process whose parent chain leads to it.
  - The process's own handle is held through the kill, so its pid can't name another process meanwhile.
  - Once it has exited nothing is killed.
  - So a stop after the exit never reaches a process that has since been given its pid.
- **Not covered:** a process whose parent ended first isn't found and lives on.
- **See:** [ADR 0133](../adr/0133-windows-reads-listeners-and-memory-and-binds-commands-to-a-job.md).

### Programs a bridge pipes, and the Ante MCP check

A program a bridge pipes, such as pi or Ante's host (`agentproc.Pipe`), stays in the bridge's job object.

- **Limits:**
  - acp-go puts every agent in a job object, killed on close.
  - A process started with `CREATE_BREAKAWAY_FROM_JOB` may leave it.
  - The daemon's stop of the bridge ends the program and what it started.
  - The bridge's own stop of the program ends the program alone.
  - The Ante MCP check's host, which the daemon pipes itself, gets a job of its own the same way. The job is ended with it.
  - The host's exit ends what it left running.
  - With no job (the system refused one), stopping the host ends the program alone.
- **See:** [ADR 0133](../adr/0133-windows-reads-listeners-and-memory-and-binds-commands-to-a-job.md).

### A terminal's program and a dev server's stop on Windows

The daemon reads which program runs on a terminal, and stops a dev server without hitting a reused pid.

- **Reads:**
  - The system's process list (`NtQuerySystemInformation`), which opens no process.
  - A process's command line, with query rights only (`NtQueryInformationProcess`, `proctree`).
- **Limits:**
  - A dev server's stop is Ctrl+C typed on its terminal.
  - Then `TerminateProcess` for what's left under it whose start time still matches.
  - The start time is read (`GetProcessTimes`) on the one handle the process is then ended through.
  - So a pid given to another process meanwhile is never ended.
- **See:** [ADR 0133](../adr/0133-windows-reads-listeners-and-memory-and-binds-commands-to-a-job.md).

### The memory card on Windows

The memory card reads other processes with the least rights Windows offers.

- **Reads:**
  - Each process's private bytes (`GetProcessMemoryInfo`).
  - The process list from `proctree`'s one `NtQuerySystemInformation` call: pids, parents' pids and starts, with no process opened.
  - Each process is opened with `PROCESS_QUERY_LIMITED_INFORMATION` alone, to read its memory.
- **Limits:** a process that can't be opened so, such as a service's or a protected one, counts 0.
- **See:** [ADR 0133](../adr/0133-windows-reads-listeners-and-memory-and-binds-commands-to-a-job.md).

### The daemon's log and console on Windows

The daemon's log is open to renames while it runs, and a daemon with no console restarts itself so nothing opens a window.

- **Writes:** `nushid.log`, opened shared for read, write and delete, so it can be renamed to rotate while open.
  - Its access is the data folder's inherited ACL, as Windows has no mode bits.
  - The process's standard output and error are a duplicate of its handle.
- **Runs:** a daemon started with no console, as the app starts it, starts its own program again and exits.
  - The new one gets the same arguments and environment, with `NUSHID_NO_WINDOW` set. It then clears that variable.
  - It is started with `CREATE_NO_WINDOW`.
  - What it starts shares that console, which has no window, rather than opening a window of its own.
- **Limits:**
  - That daemon's stderr is `nushid.log`.
  - The first opens it only after it has made the data folder and given it its DACL (`ownDataFolder`).
  - So why it couldn't start is in the log the app points at.
  - When `ownDataFolder` refuses the folder, the first starts nothing and stops on the same check itself.
  - It says why on its own stderr. The app reads that, at most about 4 KB, into `app.log`.
- **Not covered:** any process of yours may rename or delete `nushid.log` while it is open. On Unix any may anyway.
- **See:** [ADR 0124](../adr/0124-the-daemon-builds-on-windows.md).

### Sessions open elsewhere, and Ante's lock, on Windows

To match a Claude record, the daemon asks only whether its process is alive and when it started.

- **Reads:**
  - Whether a Claude record's process is alive, with `OpenProcess` and query rights only.
  - When it started (`GetProcessTimes`), to match the record's `procStartFt`.
  - Nothing else of the process.
  - The host's name (`os.Hostname`), matched against the record's `pidDomain`.
  - Whether Codex's or omp's session is held (open in another app): the first byte of its `.lock` file, read through a handle opened sharing read, write and delete. Another handle's exclusive `LockFileEx` lock refuses the read.
- **Limits:**
  - An open refused for access counts as alive, with no start time.
  - Ante's settings lock is `LockFileEx` on its `.lock` file.
  - Looking never takes the lock. The agent can still lock, write or remove the file meanwhile.
  - A shared lock isn't seen. A file another process holds open without sharing counts as held.
  - Nothing else of those processes is read.
- **See:** [ADR 0124](../adr/0124-the-daemon-builds-on-windows.md), [ADR 0162](../adr/0162-the-daemons-small-capabilities-on-windows.md), [docs/facts/claude.md](../facts/claude.md).

### Opening files without following links on Windows

A file opened without following a link must not reach the link's target.

- **Limits:**
  - `openflag.NoFollow` is CreateFile's `FILE_FLAG_OPEN_REPARSE_POINT`.
  - It opens the link or junction itself.
  - The file is refused by the stat after the open rather than by the open, as on Unix.
- **See:** [ADR 0124](../adr/0124-the-daemon-builds-on-windows.md).

### Proxies on Windows

The daemon's own connections take the environment's proxies when it names one, else your proxy settings (Settings › Network › Proxy). With auto-detect on, whoever answers `wpad` on your network can name the daemon's proxy.

- **Reads:**
  - The environment's HTTPS_PROXY, HTTP_PROXY and NO_PROXY. ALL_PROXY isn't read.
  - Else your settings, through WinHTTP's `WinHttpGetIEProxyConfigForCurrentUser`.
- **Runs:** a setup script, or one auto-detect finds (WPAD, by DHCP then DNS, as Windows' "Automatically detect settings" does). WinHTTP fetches it directly and runs it in its own service.
  - It is asked only `scheme://host:port/`.
  - Your Windows logon is never offered to the server the script comes from.
- **Sends:**
  - A GET for the setup script's URL.
  - With auto-detect on, DHCP and DNS queries for `wpad`, again at most every 5 minutes while none answers, and a GET for the script they name.
  - Each `scheme://host:port/` the daemon connects to, to the script, which can pass it on (a `dnsResolve` of the host, say).
- **Limits:**
  - WinHTTP gives the script's PROXY and HTTPS entries. A DIRECT after them is dropped, and SOCKS isn't read.
  - When auto-detect finds no script, the static list stands for 5 minutes, for every host.
  - A script that fails falls back to the static list for 30 seconds. So does a lookup still running after 30 seconds, and no other lookup starts until it ends.
  - The static list applies with its exceptions. Its `socks=` entry is used as SOCKS5.
  - A loopback host goes direct unless the exceptions hold `<-loopback>`, as Windows does.
- **Not covered:** a proxy named through WPAD sees only the hosts. The daemon's traffic to GitHub, Jira and the relay is TLS.
- **See:** [ADR 0162](../adr/0162-the-daemons-small-capabilities-on-windows.md), `internal/sysproxy`.

### Keeping the machine awake on Windows

While remote access is on, a thread of the daemon keeps Windows from idle sleep. It ends with the daemon.

- **Runs:** no program. A thread of the daemon's own holds `SetThreadExecutionState(ES_CONTINUOUS | ES_SYSTEM_REQUIRED)` until remote access is off.
- **Not covered:** closing the lid or choosing Sleep still sleeps.
- **See:** [ADR 0162](../adr/0162-the-daemons-small-capabilities-on-windows.md), `cmd/nushid/keepawake_windows.go`.

### How the Windows app starts and stops the daemon

The app starts the daemon from beside itself, and stops it only through an event the daemon made.

- **Writes:** the app's own files, `app.json`, `app.log` and `themes/`, in the daemon's data folder: `%LOCALAPPDATA%\Nushi`, or `NUSHI_DATA`.
- **Runs:** `nushid.exe` from beside `nushi.exe` when no daemon answers, never one from `PATH`.
  - It is detached. Its stderr, why it won't start, is read into `app.log`.
  - It gets the app's environment less every `NUSHI_*`/`NUSHID_*` variable, plus `NUSHID_DATA`.
- **Limits:**
  - The app stops a daemon only by its stop event.
  - The daemon makes an event named `Local\nushid-<pid>-stop` in the session's namespace.
  - The event has the default DACL: your processes only.
  - One that exists already, made by another process, isn't watched.
  - The daemon stops as on SIGTERM when the event is set.
  - The app sets the one named by the pid the daemon's Ping gave over the socket, with only the right to set it.
  - A paired device isn't told the pid.
- **See:** [ADR 0125](../adr/0125-the-app-runs-on-windows.md), [ADR 0134](../adr/0134-the-apps-capabilities-on-windows.md).

### Programs and pages the Windows app opens

The app hands pages, mail, files and folders to other programs. A file address could otherwise be run by the app its type has.

- **Runs:**
  - Every program on its own, with the same environment less Nushi's variables.
  - A system program by its full path under `%SystemRoot%`, never one from `PATH`:

    ```
    explorer.exe
    notepad.exe
    System32\reg.exe
    ```

- **Limits:**
  - A page opens only when its address is http, https or file.
  - It opens in the program Windows associates with `https`, your choice, read with `AssocQueryStringW`.
  - That program gets the address as one argument.
  - So a file is shown by the browser, never run by the app its type has.
  - A `mailto:` address only goes to Explorer, which hands it to your mail app.
  - Open as text gives a path to what `.txt` opens, else Notepad, whatever the file is.
  - Show in Explorer asks the shell to show the file selected: shell32's `SHOpenFolderAndSelectItems`, in-process, the path whole.
  - Open folder gives a folder's path to Explorer.
- **See:** [ADR 0125](../adr/0125-the-app-runs-on-windows.md), [ADR 0134](../adr/0134-the-apps-capabilities-on-windows.md).

### Pasting on Windows

Ctrl+V reads the clipboard in-process, through user32.

- **Reads:**
  - Explorer's copied files, as their paths (`CF_HDROP`).
  - When it holds no text, a picture: an app's PNG, or its bitmap (`CF_DIB`) drawn as PNG by the app.
- **Writes:** nothing to the clipboard.
- **See:** [ADR 0134](../adr/0134-the-apps-capabilities-on-windows.md).

### Spell check on Windows

Spell check is Windows's own checker, so the words checked go only to it.

- **Runs:** `ISpellChecker` through COM, in-process. Its providers read your dictionaries.
- **Writes:** Add to dictionary writes the word to Windows's user dictionary for your language:

  ```
  %APPDATA%\Microsoft\Spelling\<language>\default.dic
  ```

  - Every app that checks with Windows's checker reads it.
- **Limits:** Ignore lasts the session.
- **See:** [ADR 0125](../adr/0125-the-app-runs-on-windows.md), [ADR 0134](../adr/0134-the-apps-capabilities-on-windows.md).

### Font menus on Windows

The font menus list installed fonts from the registry.

- **Runs:** `reg query` on the registry's font lists, names only.
- **Limits:** each name is kept only if it can be a family's name.
- **See:** [ADR 0114](../adr/0114-app-and-code-fonts.md), [ADR 0125](../adr/0125-the-app-runs-on-windows.md).

### Not on Windows yet

Some of the app's features do nothing on Windows yet.

- **Limits:**
  - Notifications and Start at login do nothing there yet.
  - Pages have their own entries, in [Web views](web-views.md#pages-on-windows-the-folder-served-as-a-site).
- **See:** [ADR 0125](../adr/0125-the-app-runs-on-windows.md), [ADR 0134](../adr/0134-the-apps-capabilities-on-windows.md).
